// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package achievements

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/png" // PNG decoder for badge images
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/netutil"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/go-rcheevos"
)

// Notification interface for showing achievement popups
type Notification interface {
	ShowDefault(message string)
	ShowAchievementWithBadge(title, description string, badge *ebiten.Image)
	SetBadge(badge *ebiten.Image) // Update badge after async fetch
	PlaySound(soundData []byte)   // Play sound through notification audio stream
}

// ScreenshotFunc is called when an achievement triggers to capture a
// screenshot. It receives the achievement's title and id.
type ScreenshotFunc func(title string, id uint32)

// Manager wraps the rcheevos client for RetroAchievements integration
type Manager struct {
	client       *rcheevos.Client
	httpClient   *http.Client
	notification Notification
	userAgent    string // Cached User-Agent string
	config       *storage.Config
	consoleID    uint32
	bigEndian    bool // core stores work RAM big-endian; RA memory is little-endian, so reads are byte-swapped

	// memory is the emulator memory rcheevos reads, nil when none. rcheevos
	// reads it from the emulation goroutine for every memory access, so it
	// is an atomic pointer rather than a field under mu.
	memory atomic.Pointer[memorySource]

	// State
	mu         sync.Mutex
	loggedIn   bool
	username   string
	gameLoaded bool

	// Callback for unlock events
	screenshotFunc ScreenshotFunc

	// Progress dirty flag (set when achievements unlock, cleared when detail screen refreshes)
	progressDirty bool

	// Unlock sound
	unlockSoundData []byte

	// Badge cache (gameID<<32 | achievementID -> image)
	badgeCache map[uint64]*ebiten.Image
	// Game image cache (gameID -> image)
	gameImageCache map[uint32]*ebiten.Image
	// Shared sentinel cached for badges/images whose fetch failed, so a bad
	// URL is not requested from the server again for the session.
	missingImage *ebiten.Image

	// Cached achievements for the current game session (populated on LoadGame)
	cachedAchievements []*rcheevos.Achievement
	cachedGameTitle    string

	// Library data for achievement viewing (pre-fetched)
	hashLibraryMap   map[string]uint32                      // MD5 hash -> gameID lookup
	userProgressMap  map[uint32]*rcheevos.UserProgressEntry // gameID -> progress
	librariesLoaded  bool
	librariesLoading bool
}

// NewManager creates a new achievement manager
func NewManager(notification Notification, config *storage.Config, appName, appVersion string, consoleID uint32, bigEndian bool, sampleRate int) *Manager {
	m := &Manager{
		// HTTPS only, for API calls, their redirects and image downloads.
		httpClient:      netutil.NewClient(netutil.HTTPTimeout),
		notification:    notification,
		config:          config,
		consoleID:       consoleID,
		bigEndian:       bigEndian,
		unlockSoundData: generateUnlockSound(sampleRate),
		badgeCache:      make(map[uint64]*ebiten.Image),
		gameImageCache:  make(map[uint32]*ebiten.Image),
	}

	// Create rcheevos client with memory and server callbacks. The client
	// starts in hardcore mode, which this emulator does not support, so
	// turn it off before any login or game load.
	m.client = rcheevos.NewClient(m.readMemory, m.serverCall)
	m.client.SetHardcoreEnabled(false)

	// Build User-Agent string: "AppName/Version rcheevos/X.X.X"
	rcheevosUA := m.client.GetUserAgentClause()
	m.userAgent = fmt.Sprintf("%s/%s %s", appName, appVersion, rcheevosUA)

	// Set up event handler
	m.client.SetEventHandler(m.handleEvent)

	return m
}

// IsLoggedIn returns whether a user is currently logged in
func (m *Manager) IsLoggedIn() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loggedIn
}

// IsEnabled returns whether achievements are enabled in config
func (m *Manager) IsEnabled() bool {
	return m.config.RetroAchievements().Enabled
}

// IsSpectatorMode returns whether spectator mode is enabled in config
func (m *Manager) IsSpectatorMode() bool {
	return m.config.RetroAchievements().SpectatorMode
}

// SetScreenshotFunc sets the callback for taking screenshots on achievement unlock
func (m *Manager) SetScreenshotFunc(fn ScreenshotFunc) {
	m.screenshotFunc = fn
}

// IsProgressDirty returns true if achievements were unlocked since the last check.
// Used by the detail screen to know when to refresh cached progress data.
func (m *Manager) IsProgressDirty() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.progressDirty
}

// ClearProgressDirty clears the dirty flag after the detail screen refreshes.
func (m *Manager) ClearProgressDirty() {
	m.mu.Lock()
	m.progressDirty = false
	m.mu.Unlock()
}

// GetUsername returns the logged in username
func (m *Manager) GetUsername() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.username
}

// Login authenticates with RetroAchievements using username and password
func (m *Manager) Login(username, password string, callback func(success bool, token string, err error)) {
	m.client.LoginWithPassword(username, password, func(result int, errorMessage string) {
		if result != rcheevos.OK {
			callback(false, "", fmt.Errorf("login failed: %s", errorMessage))
			return
		}

		user := m.client.GetUser()
		if user == nil {
			callback(false, "", fmt.Errorf("login succeeded but user info unavailable"))
			return
		}

		m.mu.Lock()
		m.loggedIn = true
		m.username = user.Username
		m.mu.Unlock()

		callback(true, user.Token, nil)
	})
}

// LoginWithToken authenticates with RetroAchievements using a stored token.
// The result code is passed through so callers can distinguish credential
// errors (e.g. ExpiredToken) from network errors (e.g. NoResponse).
func (m *Manager) LoginWithToken(username, token string, callback func(success bool, result int, err error)) {
	m.client.LoginWithToken(username, token, func(result int, errorMessage string) {
		if result != rcheevos.OK {
			callback(false, result, fmt.Errorf("token login failed: %s", errorMessage))
			return
		}

		user := m.client.GetUser()
		if user == nil {
			callback(false, rcheevos.OK, fmt.Errorf("login succeeded but user info unavailable"))
			return
		}

		m.mu.Lock()
		m.loggedIn = true
		m.username = user.Username
		m.mu.Unlock()

		callback(true, rcheevos.OK, nil)
	})
}

// Logout logs out the current user and clears all caches
func (m *Manager) Logout() {
	m.client.Logout()

	m.mu.Lock()
	m.loggedIn = false
	m.username = ""
	m.gameLoaded = false
	m.cachedAchievements = nil
	m.cachedGameTitle = ""
	m.progressDirty = false
	m.badgeCache = make(map[uint64]*ebiten.Image)
	m.gameImageCache = make(map[uint32]*ebiten.Image)
	m.hashLibraryMap = nil
	m.userProgressMap = nil
	m.librariesLoaded = false
	m.mu.Unlock()
}

// memorySource holds the emulator rcheevos reads memory from.
type memorySource struct {
	emu EmulatorInterface
}

// SetEmulator sets the emulator for memory access
func (m *Manager) SetEmulator(emu EmulatorInterface) {
	m.memory.Store(&memorySource{emu: emu})
}

// loadWith applies client settings, runs start (which kicks off an async load
// using the supplied callback), and waits for completion with a timeout. It is
// the shared body of the ROM and disc load paths.
func (m *Manager) loadWith(start func(rcheevos.LoadGameCallbackFunc)) error {
	m.mu.Lock()
	loggedIn := m.loggedIn
	m.mu.Unlock()
	if !loggedIn {
		return fmt.Errorf("not logged in")
	}

	// Apply client settings from config before loading
	ra := m.config.RetroAchievements()
	m.client.SetEncoreModeEnabled(ra.EncoreMode)
	if ra.SpectatorMode {
		m.client.SetSpectatorModeEnabled(true)
	}

	// Use a channel to capture the async result
	done := make(chan error, 1)

	start(func(result int, errorMessage string) {
		if result != rcheevos.OK {
			done <- fmt.Errorf("failed to load game: %s", errorMessage)
			return
		}

		m.mu.Lock()
		m.gameLoaded = true
		m.mu.Unlock()

		// Cache achievements for this session
		m.cacheAchievements()

		done <- nil
	})

	// Wait for the callback with a timeout
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		return fmt.Errorf("game load timed out")
	}
}

// LoadGame identifies and loads a ROM (cartridge) game for achievement
// tracking. If md5Hash is provided and non-empty it is used directly (fast
// path); otherwise the hash is computed from romData. consoleID specifies the
// RetroAchievements console ID for hash computation.
func (m *Manager) LoadGame(romData []byte, filePath string, md5Hash string, consoleID uint32) error {
	return m.loadWith(func(cb rcheevos.LoadGameCallbackFunc) {
		if md5Hash != "" {
			m.client.LoadGame(md5Hash, cb)
		} else {
			m.client.IdentifyAndLoadGame(consoleID, filePath, romData, cb)
		}
	})
}

// LoadGameFromDisc identifies and loads a disc-based game for achievement
// tracking, reading sectors through disc so rcheevos hashes it directly (any
// image format works). consoleID specifies the RetroAchievements console ID.
func (m *Manager) LoadGameFromDisc(disc rcheevos.CDReader, consoleID uint32) error {
	return m.loadWith(func(cb rcheevos.LoadGameCallbackFunc) {
		m.client.IdentifyAndLoadGameFromDisc(consoleID, disc, cb)
	})
}

// badgeCacheKey creates a composite cache key from game ID and achievement ID
func badgeCacheKey(gameID, achievementID uint32) uint64 {
	return (uint64(gameID) << 32) | uint64(achievementID)
}

// getMissingImage returns the shared sentinel image used to mark a badge or
// game image whose fetch failed. Caching it under the relevant key prevents the
// failed URL from being requested from the server again. The image is empty
// (transparent), so a missing badge simply renders blank rather than as a
// permanent loading placeholder. Must be called while holding m.mu.
func (m *Manager) getMissingImage() *ebiten.Image {
	if m.missingImage == nil {
		m.missingImage = ebiten.NewImage(1, 1)
	}
	return m.missingImage
}

// getBadge returns a cached badge or fetches it on-demand
func (m *Manager) getBadge(achievementID uint32, url string) *ebiten.Image {
	if url == "" {
		return nil
	}

	game := m.client.GetGame()
	if game == nil {
		return nil
	}
	cacheKey := badgeCacheKey(game.ID, achievementID)

	// Check cache first
	m.mu.Lock()
	if img, ok := m.badgeCache[cacheKey]; ok {
		m.mu.Unlock()
		return img
	}
	m.mu.Unlock()

	// Fetch on-demand. On failure cache the missing-image sentinel so the
	// failed URL is not requested again.
	img := m.fetchImage(url)
	m.mu.Lock()
	if img == nil {
		img = m.getMissingImage()
	}
	m.badgeCache[cacheKey] = img
	m.mu.Unlock()
	return img
}

// getGameImage returns the cached game image or fetches it on-demand
func (m *Manager) getGameImage() *ebiten.Image {
	game := m.client.GetGame()
	if game == nil {
		return nil
	}

	// Check cache first
	m.mu.Lock()
	if img, ok := m.gameImageCache[game.ID]; ok {
		m.mu.Unlock()
		return img
	}
	m.mu.Unlock()

	url := m.client.GetGameImageURL()
	if url == "" {
		return nil
	}

	img := m.fetchImage(url)
	m.mu.Lock()
	if img == nil {
		img = m.getMissingImage()
	}
	m.gameImageCache[game.ID] = img
	m.mu.Unlock()
	return img
}

// fetchImage downloads an image from a URL and returns an ebiten.Image
func (m *Manager) fetchImage(url string) *ebiten.Image {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("[RetroAchievements] Failed to create image request: %v", err)
		return nil
	}
	req.Header.Set("User-Agent", m.userAgent)

	resp, err := m.httpClient.Do(req)
	if err != nil {
		log.Printf("[RetroAchievements] Failed to fetch image: %v", err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("[RetroAchievements] Image fetch returned status %d", resp.StatusCode)
		return nil
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBadgeBytes+1))
	if err != nil {
		log.Printf("[RetroAchievements] Failed to read image: %v", err)
		return nil
	}
	if len(data) > maxBadgeBytes {
		log.Printf("[RetroAchievements] Image is larger than %d bytes", maxBadgeBytes)
		return nil
	}
	img, err := decodeBadge(data)
	if err != nil {
		log.Printf("[RetroAchievements] Failed to decode image: %v", err)
		return nil
	}

	return ebiten.NewImageFromImage(img)
}

const (
	// maxBadgeBytes is the most bytes read for one badge or game image.
	maxBadgeBytes = 1024 * 1024
	// maxBadgeDimension is the largest width or height of a badge or game
	// image that is decoded. These images are small icons. The size is read
	// from the header and checked before decoding, so a small file cannot
	// claim a size that exhausts memory when decoded or exceeds the GPU
	// texture limit when uploaded.
	maxBadgeDimension = 512
)

// decodeBadge decodes a badge or game image, refusing one whose header
// claims more than maxBadgeDimension on either side.
func decodeBadge(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxBadgeDimension || cfg.Height > maxBadgeDimension {
		return nil, fmt.Errorf("image is %dx%d, larger than %dx%d", cfg.Width, cfg.Height, maxBadgeDimension, maxBadgeDimension)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// DoFrame processes achievements for the current frame
func (m *Manager) DoFrame() {
	if !m.config.RetroAchievements().Enabled {
		return
	}

	m.mu.Lock()
	loggedIn := m.loggedIn
	gameLoaded := m.gameLoaded
	m.mu.Unlock()

	if !loggedIn || !gameLoaded {
		return
	}

	m.client.DoFrame()
}

// Idle processes periodic tasks when paused
func (m *Manager) Idle() {
	m.mu.Lock()
	loggedIn := m.loggedIn
	m.mu.Unlock()

	if !loggedIn {
		return
	}

	m.client.Idle()
}

// Reset restarts the tracking of the loaded game's achievements after the
// console was reset. Unlocked achievements stay unlocked. It does nothing
// when no game is loaded.
func (m *Manager) Reset() {
	m.client.Reset()
}

// ChangeDisc tells the library that the disc in the drive was changed to one
// with hash (see ComputeGameHashFromDisc). The game's progress is kept. The
// library may ask the server about the hash first, and a failure is only
// logged. It does nothing when no game is loaded or hash is empty.
func (m *Manager) ChangeDisc(hash string) {
	if hash == "" || !m.IsGameLoaded() {
		return
	}
	m.client.ChangeMedia(hash, func(result int, errorMessage string) {
		if result != rcheevos.OK {
			log.Printf("Failed to change the achievements' disc: %s", errorMessage)
		}
	})
}

// IsGameLoaded reports whether a game's achievements are loaded
func (m *Manager) IsGameLoaded() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gameLoaded
}

// UnloadGame unloads the current game
func (m *Manager) UnloadGame() {
	m.mu.Lock()
	wasLoaded := m.gameLoaded
	m.gameLoaded = false
	m.memory.Store(nil)
	m.cachedAchievements = nil
	m.cachedGameTitle = ""
	m.mu.Unlock()

	if wasLoaded {
		m.client.UnloadGame()
		// Disable spectator mode after unload so it doesn't persist to next session
		m.client.SetSpectatorModeEnabled(false)
	}
}

// Destroy cleans up the client resources
func (m *Manager) Destroy() {
	m.client.Destroy()
}

// readMemory is the memory callback for rcheevos. It delegates to the core
// adapter's ReadMemoryFlat, which maps flat addresses to internal memory
// regions.
//
// RetroAchievements memory is always little-endian (the reference environment
// normalizes big-endian cores to host order before sets are authored). A core
// that stores work RAM big-endian therefore needs each byte presented from
// address^1, giving rcheevos the 16-bit byte-swapped (little-endian) view its
// operators expect. Little-endian cores pass through unchanged.
func (m *Manager) readMemory(address uint32, buffer []byte) uint32 {
	src := m.memory.Load()
	if src == nil {
		return 0
	}
	if !m.bigEndian {
		return src.emu.ReadMemoryFlat(address, buffer)
	}
	var one [1]byte
	var n uint32
	for i := range buffer {
		if src.emu.ReadMemoryFlat((address+uint32(i))^1, one[:]) != 1 {
			return n
		}
		buffer[i] = one[0]
		n++
	}
	return n
}

// serverCall handles HTTP requests to the RetroAchievements API
func (m *Manager) serverCall(request *rcheevos.ServerRequest) {
	go func() {
		var resp *http.Response
		var err error

		// Create request with User-Agent header
		var req *http.Request
		if request.PostData != "" {
			// POST request
			req, err = http.NewRequest("POST", request.URL, strings.NewReader(request.PostData))
			if err == nil {
				req.Header.Set("Content-Type", request.ContentType)
			}
		} else {
			// GET request
			req, err = http.NewRequest("GET", request.URL, nil)
		}

		if err != nil {
			log.Printf("[RetroAchievements] Failed to create request: %v", err)
			request.Respond(nil, 0)
			return
		}

		req.Header.Set("User-Agent", m.userAgent)
		resp, err = m.httpClient.Do(req)

		if err != nil {
			log.Printf("[RetroAchievements] HTTP error: %v", err)
			request.Respond(nil, 0)
			return
		}
		defer resp.Body.Close()

		body, err := readResponseBody(resp.Body)
		if err != nil {
			log.Printf("[RetroAchievements] Read error: %v", err)
			request.Respond(nil, resp.StatusCode)
			return
		}

		request.Respond(body, resp.StatusCode)
	}()
}

// maxResponseBytes is the largest API response read. The largest
// console has library is 215 KB.  The limit leaves a wide
// margin while keeping a hostile or broken server from sending an endless
// body.
const maxResponseBytes = 16 * 1024 * 1024

// errResponseTooLarge is returned when a response is longer than
// maxResponseBytes.
var errResponseTooLarge = errors.New("response larger than 16 MiB")

// readResponseBody reads a response body of at most maxResponseBytes.
func readResponseBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponseBytes {
		return nil, errResponseTooLarge
	}
	return body, nil
}

// handleEvent processes achievement events
func (m *Manager) handleEvent(event *rcheevos.Event) {
	switch event.Type {
	case rcheevos.EventAchievementTriggered:
		if event.Achievement == nil || m.notification == nil {
			return
		}

		// Copy values we need (event may become invalid after handler returns)
		title := event.Achievement.Title
		description := event.Achievement.Description
		achievementID := event.Achievement.ID
		badgeURL := m.client.GetAchievementImageURL(event.Achievement, rcheevos.AchievementStateUnlocked)

		// The server sends the "Unknown Emulator" hardcore warning as an
		// achievement for every game. Hardcore mode is never on here, so
		// the warning is dropped.
		if strings.Contains(title, "Unknown Emulator") ||
			strings.Contains(description, "Hardcore unlocks cannot be earned") {
			return
		}

		// Mark progress as dirty and update cache
		m.mu.Lock()
		m.progressDirty = true

		// Update cached achievement to mark as unlocked and move to end of list
		m.updateCachedAchievementUnlocked(achievementID)
		m.mu.Unlock()

		// Get cached badge
		game := m.client.GetGame()
		var cachedBadge *ebiten.Image
		if game != nil {
			m.mu.Lock()
			cachedBadge = m.badgeCache[badgeCacheKey(game.ID, achievementID)]
			m.mu.Unlock()
		}

		ra := m.config.RetroAchievements()

		// Play unlock sound
		if ra.UnlockSound && len(m.unlockSoundData) > 0 {
			m.notification.PlaySound(m.unlockSoundData)
		}

		// Take screenshot
		if ra.AutoScreenshot && m.screenshotFunc != nil {
			m.screenshotFunc(title, achievementID)
		}

		// Show notification
		if ra.ShowNotification {
			if cachedBadge != nil {
				m.notification.ShowAchievementWithBadge(title, description, cachedBadge)
			} else {
				// Show notification immediately without badge, fetch async
				m.notification.ShowAchievementWithBadge(title, description, nil)

				// Fetch badge in background and update notification
				go func() {
					badge := m.getBadge(achievementID, badgeURL)
					if badge != nil {
						m.notification.SetBadge(badge)
					}
				}()
			}
		}
	case rcheevos.EventGameCompleted:
		if m.notification != nil && m.config.RetroAchievements().ShowNotification {
			// Check cache first
			game := m.client.GetGame()
			var cachedImg *ebiten.Image
			if game != nil {
				m.mu.Lock()
				cachedImg = m.gameImageCache[game.ID]
				m.mu.Unlock()
			}

			if cachedImg != nil {
				m.notification.ShowAchievementWithBadge("Game Mastered!", "All achievements unlocked", cachedImg)
			} else {
				// Show immediately, fetch image async
				m.notification.ShowAchievementWithBadge("Game Mastered!", "All achievements unlocked", nil)
				go func() {
					gameImg := m.getGameImage()
					if gameImg != nil {
						m.notification.SetBadge(gameImg)
					}
				}()
			}
		}
	case rcheevos.EventServerError:
		if event.ServerError != nil {
			log.Printf("[RetroAchievements] Server error: %s", event.ServerError.ErrorMessage)
		}
	}
}

// --- Achievement Viewing API ---

// cacheAchievements fetches and caches achievements for the current game session.
// Called internally after LoadGame succeeds.
func (m *Manager) cacheAchievements() {
	// Clear old cache first
	m.mu.Lock()
	m.cachedAchievements = nil
	m.cachedGameTitle = ""
	m.mu.Unlock()

	list := m.client.CreateAchievementList(rcheevos.AchievementCategoryCore, rcheevos.AchievementListGroupingLockState)
	if list == nil {
		return
	}
	defer list.Destroy()

	allAchievements := list.GetAllAchievements()

	// Filter out 0-point achievements (warnings like "Unknown Emulator")
	// and sort: locked first, unlocked at bottom
	var locked []*rcheevos.Achievement
	var unlocked []*rcheevos.Achievement
	for _, ach := range allAchievements {
		if ach.Points == 0 {
			continue
		}
		if ach.Unlocked != rcheevos.AchievementUnlockedNone {
			unlocked = append(unlocked, ach)
		} else {
			locked = append(locked, ach)
		}
	}

	m.mu.Lock()
	m.cachedAchievements = append(locked, unlocked...)
	if game := m.client.GetGame(); game != nil {
		m.cachedGameTitle = game.Title
	}
	m.mu.Unlock()
}

// GetCachedAchievements returns a copy of the cached achievement list for the
// current game: a new slice of copied achievements, which unlocks reported
// on the emulation goroutine never change. Returns nil if no game is loaded.
func (m *Manager) GetCachedAchievements() []*rcheevos.Achievement {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cachedAchievements == nil {
		return nil
	}
	list := make([]*rcheevos.Achievement, len(m.cachedAchievements))
	for i, ach := range m.cachedAchievements {
		c := *ach
		list[i] = &c
	}
	return list
}

// GetCachedGameTitle returns the cached game title.
func (m *Manager) GetCachedGameTitle() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cachedGameTitle
}

// updateCachedAchievementUnlocked marks an achievement as unlocked in the cache
// and moves it to the end of the list (unlocked section).
// Must be called while holding m.mu.
func (m *Manager) updateCachedAchievementUnlocked(achievementID uint32) {
	for i, ach := range m.cachedAchievements {
		if ach.ID == achievementID {
			// Mark as unlocked
			ach.Unlocked = rcheevos.AchievementUnlockedSoftcore

			// Move to end of list (unlocked section)
			m.cachedAchievements = append(m.cachedAchievements[:i], m.cachedAchievements[i+1:]...)
			m.cachedAchievements = append(m.cachedAchievements, ach)
			return
		}
	}
}

// GetGame returns information about the currently loaded game.
// Returns nil if no game is loaded.
func (m *Manager) GetGame() *rcheevos.Game {
	return m.client.GetGame()
}

// GetBadgeImage returns a cached badge image for an achievement.
// Always returns the colored (unlocked) version - caller applies grayscale if needed.
// Returns nil if the badge is not yet cached.
func (m *Manager) GetBadgeImage(achievementID uint32) *ebiten.Image {
	game := m.client.GetGame()
	if game == nil {
		return nil
	}

	cacheKey := badgeCacheKey(game.ID, achievementID)
	m.mu.Lock()
	img := m.badgeCache[cacheKey]
	m.mu.Unlock()
	return img
}

// GetBadgeImageAsync fetches a badge image asynchronously.
// Always fetches the colored (unlocked) version - caller applies grayscale if needed.
// The callback is called when the image is ready (may be nil on error).
func (m *Manager) GetBadgeImageAsync(achievementID uint32, callback func(*ebiten.Image)) {
	ach := m.client.GetAchievement(achievementID)
	if ach == nil {
		if callback != nil {
			callback(nil)
		}
		return
	}

	// Always fetch the colored (unlocked) badge - grayscale is applied at display time
	url := m.client.GetAchievementImageURL(ach, rcheevos.AchievementStateUnlocked)

	go func() {
		badge := m.getBadge(achievementID, url)
		if callback != nil {
			callback(badge)
		}
	}()
}

// --- Library Pre-loading API ---

// EnsureLibrariesLoaded fetches the hash library and user progress if not
// already cached. Call this when logged in to pre-fetch data for the detail
// screen.
func (m *Manager) EnsureLibrariesLoaded(callback func(success bool)) {
	m.mu.Lock()
	if m.librariesLoaded {
		m.mu.Unlock()
		if callback != nil {
			callback(true)
		}
		return
	}
	if m.librariesLoading {
		m.mu.Unlock()
		// Another goroutine is loading - wait for it
		go func() {
			for {
				m.mu.Lock()
				if !m.librariesLoading {
					loaded := m.librariesLoaded
					m.mu.Unlock()
					if callback != nil {
						callback(loaded)
					}
					return
				}
				m.mu.Unlock()
				time.Sleep(50 * time.Millisecond)
			}
		}()
		return
	}
	m.librariesLoading = true
	m.mu.Unlock()

	var wg sync.WaitGroup
	var hashErr, progressErr error

	wg.Add(2)

	// Fetch hash library
	m.client.FetchHashLibrary(m.consoleID, func(result int, errorMessage string, library *rcheevos.HashLibrary) {
		defer wg.Done()
		if result != rcheevos.OK {
			hashErr = fmt.Errorf("fetch hash library: %s", errorMessage)
			return
		}
		if library != nil {
			m.mu.Lock()
			m.hashLibraryMap = make(map[string]uint32, len(library.Entries))
			for _, entry := range library.Entries {
				m.hashLibraryMap[entry.Hash] = entry.GameID
			}
			m.mu.Unlock()
		}
	})

	// Fetch user progress
	m.client.FetchAllUserProgress(m.consoleID, func(result int, errorMessage string, progress *rcheevos.AllUserProgress) {
		defer wg.Done()
		if result != rcheevos.OK {
			progressErr = fmt.Errorf("fetch user progress: %s", errorMessage)
			return
		}
		if progress != nil {
			m.mu.Lock()
			m.userProgressMap = make(map[uint32]*rcheevos.UserProgressEntry, len(progress.Entries))
			for _, entry := range progress.Entries {
				m.userProgressMap[entry.GameID] = entry
			}
			m.mu.Unlock()
		}
	})

	// Wait for both to complete
	go func() {
		wg.Wait()

		m.mu.Lock()
		m.librariesLoading = false
		if hashErr == nil && progressErr == nil {
			m.librariesLoaded = true
		} else {
			if hashErr != nil {
				log.Printf("[RetroAchievements] %v", hashErr)
			}
			if progressErr != nil {
				log.Printf("[RetroAchievements] %v", progressErr)
			}
		}
		loaded := m.librariesLoaded
		m.mu.Unlock()

		if callback != nil {
			callback(loaded)
		}
	}()
}

// RefreshUserProgress re-fetches user progress data from the server.
// Call this after achievements are unlocked to update cached progress.
func (m *Manager) RefreshUserProgress(callback func(success bool)) {
	m.client.FetchAllUserProgress(m.consoleID, func(result int, errorMessage string, progress *rcheevos.AllUserProgress) {
		if result != rcheevos.OK {
			log.Printf("[RetroAchievements] refresh user progress: %s", errorMessage)
			if callback != nil {
				callback(false)
			}
			return
		}
		if progress != nil {
			m.mu.Lock()
			m.userProgressMap = make(map[uint32]*rcheevos.UserProgressEntry, len(progress.Entries))
			for _, entry := range progress.Entries {
				m.userProgressMap[entry.GameID] = entry
			}
			m.mu.Unlock()
		}
		if callback != nil {
			callback(true)
		}
	})
}

// LookupGameProgress returns user progress for a game by MD5 hash.
// Returns (false, nil) if the game is not in the RetroAchievements database.
// Returns (true, nil) if the game exists but user has no progress.
// Returns (true, progress) if the game exists and user has progress.
func (m *Manager) LookupGameProgress(md5Hash string) (found bool, progress *rcheevos.UserProgressEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.hashLibraryMap == nil {
		return false, nil
	}

	gameID, ok := m.hashLibraryMap[strings.ToLower(md5Hash)]
	if !ok {
		return false, nil
	}

	if m.userProgressMap == nil {
		return true, nil
	}

	return true, m.userProgressMap[gameID]
}

// ComputeGameHash generates the MD5 hash for ROM data in rcheevos format.
// consoleID specifies the RetroAchievements console ID for hash computation.
func (m *Manager) ComputeGameHash(romData []byte, consoleID uint32) string {
	return rcheevos.HashFromBuffer(consoleID, romData)
}

// ComputeGameHashFromDisc generates the MD5 hash for a disc-based game by
// reading sectors through disc (rcheevos applies the console-specific hashing).
func (m *Manager) ComputeGameHashFromDisc(disc rcheevos.CDReader, consoleID uint32) string {
	return rcheevos.HashFromDisc(consoleID, disc)
}
