# CDROM Disk Images CHD (MAME)

Source: https://psx-spx.consoledev.net/cdromfileformats/ (section "CDROM Disk Images CHD (MAME)")

Retrieved: 2026-12-17

All numbers are stored in Motorola (big-endian) byte ordering.

## V1/V2 header (hdcomp)

V1/V2 contains harddisk related header entries (and apparently does't support
cdroms).

```
000h 08h  ID "MComprHD" (MAME Compressed Hunks of Data)
008h 4    Header size    (4Ch=V1, 50h=V2)
00Ch 4    Header version (probably 01h=V1, 02h=V2)
010h 4    Flags (bit0=DriveHasParent, bit1=AllowWrites)
014h 4    Compression type (0=None, 1=ZLIB)
018h 4    Number of sectors per hunk
01Ch 4    Total number of hunks represented
020h 4    Number of cylinders on hard disk
024h 4    Number of heads on hard disk
028h 4    Number of sectors on hard disk
02Ch 10h  MD5 checksum on raw data
03Ch 10h  MD5 checksum on parent file
N/A  -    V1: Uses fixed 200h-byte Sector size
04Ch (4)  V2: Number of bytes per sector
...  ?    Supposedly followed by map and/or data at whatever locations
```

## V3/V4 header (chdman)

V3/V4 are inventing new "metadata" for info about harddisks or cdroms.

```
000h 08h  ID "MComprHD" (MAME Compressed Hunks of Data)
008h 4    Header size    (78h=V3, 6Ch=V4)
00Ch 4    Header version (03h=V3, 04h=V4)
010h 4    Flags (bit0=DriveHasParent, bit1=AllowWrites)
014h 4    Compression type (0=None, 1=ZLIB, 2=ZLIB_PLUS) (V4: 3=AV)
018h 4    Total number of hunks represented    (N)       (92h)
01Ch 08h  Total size of all uncompressed hunks (N*2640h) (15D080h)
024h 08h  Offset to the first blob of metadata
02Ch 10h  V3: MD5 checksum on raw data                ;\
03Ch 10h  V3: MD5 checksum on parent file             ;
04Ch 4    V3: Number of bytes per hunk (2640h=990h*4) ; V3
050h 14h  V3: SHA1 checksum on raw data               ;
064h 14h  V3: SHA1 checksum on parent file            ;/
02Ch 4    V4: Number of bytes per hunk (2640h=990h*4) ;\
030h 14h  V4: SHA1 checksum on raw+meta               ; V4
044h 14h  V4: SHA1 checksum on raw+meta of parent     ;
058h 14h  V4: SHA1 checksum on raw data               ;/
...  N*10h Map entries (for each hunk)
...  10h   Map end marker ("EndOfListCookie",00h)
...  ..    Metadata Chunk(s)
...  ..    Compressed Sectors (aka hunks)
```

## V5 header (chdman)

```
000h 8    ID "MComprHD" (MAME Compressed Hunks of Data)
008h 4    Header size    (7Ch=V5)
00Ch 4    Header version (05h=V5)
010h 4    Compressor 0 (usually "cdlz"=cdrom/lzma)
014h 4    Compressor 1 (usually "cdzl"=cdrom/zlib)
018h 4    Compressor 2 (usually "cdfl"=cdrom/flac)
01Ch 4    Compressor 3 (usually 0=none)
020h 8    Total size of all uncompressed hunks    (N*4C80h-HunkPadding)
028h 8    Offset to Map                           (3D797h)
030h 8    Offset to first Metadata chunk          (7Ch)
038h 4    Number of bytes per hunk (512k maximum) (990h*8) (4C80h)
03Ch 4    Number of bytes per sector              (990h)   (30h+60h)
040h 14h  SHA1 on raw data
054h 14h  SHA1 on raw+meta
068h 14h  SHA1 on raw+meta of parent (0=No parent)
...  ..   Metadata Chunk(s)
...  ..   Padding to BytesPerHunk-boundary    ;\when uncompressed
...  ..   Uncompressed Sectors (aka hunks)    ;/
...  ..   Compressed Sectors (aka hunks)      ;-when compressed
...  ..   Map
```

## CHD Metadata

### V3/V4/V5 Metadata

Overall Metadata chunk format:

```
000h 4   Chunk ID (aka Blob Tag) (eg. "CHT2" for each CDROM track)
004h 1   Flags (00h=V3, 01h=V4/V5)  ;maybe some kind of flag/type/version?
005h 3   Chunk Data Size (24bit)
008h 8   Offset to next Chunk (or 0=Last chunk)
010h ..  Chunk Data (eg. "TRACK:1 TYPE:MODE2_RAW ... POSTGAP:0",00h for CHT2)
```

There can be one or more chunks (eg. CHT2 chunk(s), one for each CDROM track).

Summary of Chunk IDs and corresponding Data entries:

```
ID_______Data_______________________________________________________
"GDDD"   "CYLS,HEADS,SECS,BPS"         ;-hard disk standard info     ;\
"IDNT"   ?                             ;-hard disk identify info     ; HDD
"KEY "   ?                             ;-hard disk key info          ;/
"CIS "   ?                             ;-pcmcia CIS info             ;-PCMCIA
"CHCD"   94Ch-byte binary (4+99*24 bytes)                            ;\
"CHTR"   "TRACK TYPE SUBTYPE FRAMES"                                 ; CD-ROM
"CHT2"   "TRACK TYPE SUBTYPE FRAMES PREGAP PGTYPE PGSUB POSTGAP"     ;/
"CHGT"   ?                                                           ;\Sega
"CHGD"   "TRACK TYPE SUBTYPE FRAMES PAD PREGAP PGTYPE PGSUB POSTGAP" ;/GD-ROM
"AVAV"   "FPS WIDTH HEIGHT INTERLACED CHANNELS SAMPLERATE"           ;\AV
"AVLD"   ?   (A/V Laserdisc frame)                                   ;/
```

### V3/V4/V5 Metadata in ASCII format

The ASCII items are separated by spaces as shown above (or commas for GDDD).

The last item in each chunk is terminated by 00h (at least so for CHTR/CHT2).

Most items are followed by a colon and decimal string (eg. `TRACK:1`), except,
TYPE, PGTYPE, SUBTYPE, PGSUB are followed by text strings (eg. `TYPE:MODE2_RAW`).

```
CYLS:#          Hard disc number of cylinders
HEADS:#         Hard disc number of heads
SECS:#          Hard disc number of sectors
BPS:#           Hard disc bytes per sector
TRACK:#         CDROM current track number (1..99)
TYPE:string     CDROM sector type/size
SUBTYPE:string  CDROM subchannel info (usually "NONE")
FRAMES:#        CDROM number of sectors per track (with/without pregap?)
PAD:#           Sega GDROM only: whatever pad value?
PREGAP:#        CDROM ... maybe number of pregap sectors? (can be HUGE !!??)
PGTYPE:string   CDROM ... whatever type?                  (usually "MODE1"??)
PGSUB:string    CDROM ... whatever subchannel             (usually "RW"??)
POSTGAP:#       CDROM ... maybe number of pstgap sectors? (usually 0)
FPS:#.######    AV Video(?)-frames per second? with 6-digit fraction? (.avi?)
WIDTH:#         AV Width      (maybe in pixels?)
HEIGHT:#        AV Height     (maybe in pixels?) (with/without interlace?)
INTERLACED:#    AV Interlace  (maybe a flag that might be maybe 0 or 1?)
CHANNELS:#      AV Channels   (maybe audio mono/stereo or so?)
SAMPLERATE:#    AV Samplerate (maybe audio samplerate, maybe in Hertz?)
```

For SUBTYPE and PGSUB:

```
"RW"      60h-byte interleaved   ;normal "cooked" 96 bytes per sector
"RW_RAW"  60h-byte uninterleaved ;raw uninterleaved 96 bytes per sector
"NONE"    0-byte                 ;no subcode data stored (default)
```

(unknown how RAW and RW_RAW differ, one format does probably store 8 bits for 8
subchannels per byte... but unknown which format is doing so?)

For TYPE and PGTYPE (and CHCD numeric type 0..7):

```
"MODE1/2048" or "MODE1"                   CHCD=0  800h-byte ;\Data Mode1
"MODE1/2352" or "MODE1_RAW"               CHCD=1  930h-byte ;/
"MODE2/2336" or "MODE2"          ;\dupe?  CHCD=2  920h-byte ;\
"MODE2/2336" or "MODE2_FORM_MIX" ;/       CHCD=5  920h-byte ;
"MODE2/2048" or "MODE2_FORM1"             CHCD=3  800h-byte ; Data Mode2
"MODE2/2324" or "MODE2_FORM2"             CHCD=4  914h-byte ;
"MODE2/2352" or "MODE2_RAW" or "CDI/2352" CHCD=6  930h-byte ;/
"AUDIO" (stored as big-endian samples!!!) CHCD=7  930h-byte ;-Audio CD-DA
```

**Caution:** AUDIO sectors are conventionally stored as 16bit little-endian
samples, but CHD is storing them in big-endian (unlike formats like CUE/BIN).

**Caution:** Older CHDMAN versions (eg. v0.146) did use nonsense
`PGTYPE:MODE1` for all tracks (including audio tracks), later versions (eg.
v0.246) did fix that issue; those newer files include a "V" prefix to indicate
that the entry contains "valid" info (eg. `PGTYPE:VAUDIO`) (except, Track 1
keeps using `PGTYPE:MODE1` without "V" and it's "MODE1" even on MODE2 discs).

### CHCD Metadata (94Ch bytes, plus 10h-byte metadata header)

```
000h 4     Number of tracks (N) (1..99)
004h N*18h Track entries
...  ..    Zeropadding to 94Ch-byte size (when less than 99 tracks)
```

Track entries:

```
000h 4     Track Type       (0..7, CHCD=# in above table) (eg. 6=MODE2_RAW)
004h 4     Subchannel Type  (0=RW, 1=RW_RAW, 2=None)
008h 4     Sector Size      (800h, 914h, 920h or 930h)
00Ch 4     Subchannel Size  (0 or 60h)
010h 4     Number of Frames (aka number of sectors)
014h 4     Padding Frames   (0..3) (to make Total Frames a multiple of 4)
```

## CHD Maps

The Maps contain info (offset, size, compression method, etc.) for the separate
compression blocks.

V1/V2 map format (64bit entries with 44bit+20bit):

```
44bit     Offset to compressed data
20bit     Size of compressed data (or uncompressed data when size=hunksize)
```

Unknown if offset is in upper or lower 44bit.

V3/V4 map entries (per hunk):

```
000h 8    Offset to compressed data  (64bit big-endian)
008h 4    CRC32 on uncompressed data (32bit big-endian)
00Ch 3    Size of compressed data    (24bit mixed-endian: Mid, Low, High)
00Fh 1    Flags, indicating compression info (=whut? maybe below V34 stuff?)
```

```
V34_MAP_ENTRY_FLAG_TYPE_MASK = 0x0f;     // what type of hunk
V34_MAP_ENTRY_FLAG_NO_CRC    = 0x10;     // no CRC is present (which CRC?)
```

V3-V4 entry types:

```
V34_MAP_ENTRY_TYPE_INVALID        = 0  invalid type
V34_MAP_ENTRY_TYPE_COMPRESSED     = 1  standard compression
V34_MAP_ENTRY_TYPE_UNCOMPRESSED   = 2  uncompressed data
V34_MAP_ENTRY_TYPE_MINI           = 3  mini: use offset as raw data
V34_MAP_ENTRY_TYPE_SELF_HUNK      = 4  same as another hunk in this file
V34_MAP_ENTRY_TYPE_PARENT_HUNK    = 5  same as a hunk in the parent file
V34_MAP_ENTRY_TYPE_2ND_COMPRESSED = 6  compressed with secondary algorithm
```

Note: Secondary algorithm is NEVER used (it seems to have been intended for
FLAC CDDA, but that was apparently never actually implemented in V3/V4).

Blurp: Secondary algorithm is "usually FLAC CDDA" (unknown where that is
defined, and if one could also select other algorithms) ("usually FLAC" might
mean "always FLAC" for cdroms, and "not used" elsewhere).

### V5 Map Formats

V5 uncompressed map format (when `[filehdr+10h]=00000000h`):

```
000h N*4  Hunk List (32bit offsets: Offset/BytesPerHunk) (usually 1,2,3..)
```

V5 compressed map format (when `[filehdr+10h]<>00000000h`):

```
000h 4    Length of compressed map
004h 6    Offset of first block (48bit)     (E4h, after meta)
00Ah 2    CRC16 on decompressed map entries
00Ch 1    bits used to encode complength
00Dh 1    bits used to encode self-refs
00Eh 1    bits used to encode parent unit refs
00Fh 1    Reserved for future use (probably zero)
010h ..   Compressed Map entries (bitstream with Huffman/RLE encoding)
```

The decompressed map entries should look as shown below (one could store them
differently, eg. as 32bit little endian values; however, they must be stored
exactly as shown below when computing the CRC16 on decompressed map entries):

```
000h 1    Compression type (0..3=Codec0..3, 4=Uncompressed, 5=Self, 6=Parent)
001h 3    Compressed length (24bit big-endian)
004h 6    Offset to compressed data (48bit big-endian)
00Ah 2    CRC16 on decompressed data (big-endian)
```

V5 compression codecs:

```
0,0,0,0 = CHD_CODEC_NONE        ;-unused (when using less than 4 codecs)
"zlib" = CHD_CODEC_ZLIB         ;\
"lzma" = CHD_CODEC_LZMA         ; general codecs
"huff" = CHD_CODEC_HUFFMAN      ;
"flac" = CHD_CODEC_FLAC         ;/
"cdzl" = CHD_CODEC_CD_ZLIB      ;\
"cdlz" = CHD_CODEC_CD_LZMA      ; general codecs with CD frontend
"cdfl" = CHD_CODEC_CD_FLAC      ;/
"avhu" = CHD_CODEC_AVHUFF       ;-A/V codecs
```

### Uncompressed V5 Map loading (when `[filehdr+10h]=00000000h`)

```
readfile(src,NumberOfHunks*4)                            ;\
i=0                                                      ; load uncomoressed
while i<NumberOfHunks                                    ; map (needed only
  ofs=bigendian32bit[src+i*4]*BytesPerHunk               ; for uncompressed
  byte[map+i*0Ch+00h]=04h             ;typ=Uncompressed  ; files, which can
  bigendian24bit[map+i*0Ch+01h]=BytesPerHunk             ; be created via
  bigendian48bit[map+i*0Ch+04h]=ofs                      ; chdman commandline
  bigendian16bit[map+i*0Ch+0Ah]=none  ;no crc            ; options)
  ofs=ofs+len, i=i+1                                     ;/
```

### Compressed V5 Map loading (when `[filehdr+10h]<>00000000h`)

```
readfile(hdr,10h)                                        ;\read map hdr and
readfile(src,bigendian32bit[hdr+0])                      ; compressed map
InitBitstream(src,BigEndianMsbFirst)                     ;/
i=0                                                      ;\
while i<10h                                              ;
  val=GetBits(4), num=1                                  ;
  if val=01h then                                        ; read huffman tree
    val=GetBits(4)                                       ;
    if val<>01h then num=GetBits(4)+3                    ;
  for j=1 to num, codesizes[i]=val, i=i+1                ;
nonlzh_explode_tree(codetree,codesizes,10h)              ;/
i=0, typ=0, num=0                                        ;\
while i<NumberOfHunks                                    ;
  if num=0                                               ; load huffman coded
    x=GetHuffCode(codetree)                              ; map type values
    if x=07h then      ;COMPRESSION_RLE_SMALL            ;
      num=GetHuffCode(codetree)+03h                      ;
    elseif x=08h then  ;COMPRESSION_RLE_LARGE            ;
      num=GetHuffCode(codetree)*10h                      ;
      num=GetHuffCode(codetree)+num+13h                  ;
    else typ=x, num=1                                    ;
  byte[map+i*0Ch+0]=typ, i=i+1, num=num-1                ;/
i=0, s=0, p=0             ;index,self,parent             ;\
o=bigendian48bit[hdr+4]   ;offset                        ; load other
while i<NumberOfHunks                                    ; map items
  typ=byte[map+i*0Ch+00h], ofs=o, len=0, crc=0           ;
  if typ<04h then len=GetBits([hdr+0Ch]), crc=GetBits(16);  ;Method 0..3
  elseif typ=04h then len=BytesPerHunk, crc=GetBits(16)  ;  ;Uncompressed
  elseif typ=05h then s=GetBits([hdr+0Dh]), ofs=s        ;  ;New Self
  elseif typ=06h then p=GetBits([hdr+0Eh]), ofs=p        ;  ;New Parent
  elseif typ=09h then typ=05h, ofs=s                     ;  ;Old Self
  elseif typ=0Ah then typ=05h, s=s+1, ofs=s              ;  ;Old Self+1
  elseif typ=0Bh then typ=06h, p=i*SectorsPerHunk, ofs=p ;  ;Direct Parent
  elseif typ=0Ch then typ=06h, ofs=p                     ;  ;Old Parent
  elseif typ=0Dh then typ=06h, p=p+SectorsPerHunk, ofs=p ;  ;Old Parent+1
  else goto error                                        ;
  byte[map+i*0Ch+00h]=typ                                ;
  bigendian24bit[map+i*0Ch+01h]=len                      ;
  bigendian48bit[map+i*0Ch+04h]=ofs                      ;
  bigendian16bit[map+i*0Ch+0Ah]=crc                      ;
  o=o+len, i=i+1                                         ;/
if bigendian16bit[hdr+0Ah]<>noncrc16(map,i*0Ch) then error ;-final crc check
```

**noncrc16:** Uses the same polynomial as for CDROM subchannels, but with
initial value FFFFh (instead 0) and with final value left un-inverted (instead
of inverting it).

**nonlzh_explode_tree:** Uses the same concept as for LZH/ARJ huffman trees
(it's storing only the number of bits per each codes, and the codes are then
automatically assigned). But CHD is doing that backwards: It's starting with
the biggest codes (instead of smallest codes). For example, if you have three
codes with size 1, 2, 2. The traditional standard assignment would be 0, 10,
11. But CHD is instead assigning them as 00, 01, 1.

## CHD Compression

### Compression V1-V4 format 0 (uncompressed)

### Compression V5 0,0,0,0 (uncompressed)

```
000h ..   Uncompressed data
```

Uncompressed format can be selected in CHD Map entries (per hunk), and in CHD
file header (per whole file).

### Compression V1-V4 format 1 (zlib) (Generic Deflate)

### Compression V1-V4 format 2 (zlib+) (Generic Deflate)

### Compression V5 "zlib" (Generic Deflate)

```
000h ..   Deflate-compressed data
```

### Compression V5 "lzma" (Generic LZMA)

```
000h ..   LZMA-compressed data (with lc=3, lp=0, pb=2) (without EOS end code)
```

### Compression V5 "flac" (Generic FLAC)

```
000h 1    Output format for 16bit samples ("L"=Little-endian, "B"=Big-endian)
001h ..   FLAC-compressed data frame(s)
```

### Compression V5 "huff" (Generic Huffman)

```
000h ..   Huffman-compressed data (small tree, large tree, plus data)
```

### Compression V5 "cdzl" (CDROM Deflate+Delate)

```
000h ..   ECC Flags, (SectorsPerHunk+7)/8 bytes ;little-endian, bit0=1st flag
...  2/3  Size of compressed Data part (SIZ)    ;big-endian, 16bit or 24bit
...  SIZ  Deflate compressed Data part          ;uncompressed=930h*N bytes
...  ..   Deflate compressed Subchannel part    ;uncompressed=60h*N bytes
```

### Compression V5 "cdlz" (CDROM LZMA+Deflate)

```
000h ..   ECC Flags, (SectorsPerHunk+7)/8 bytes ;little-endian, bit0=1st flag
...  2/3  Size of compressed Data part (SIZ)    ;big-endian, 16bit or 24bit
...  SIZ  LZMA compressed Data part             ;uncompressed=930h*N bytes
...  ..   Deflate compressed Subchannel part    ;uncompressed=60h*N bytes
```

### Compression V5 "cdfl" (CDROM FLAC+Deflate)

```
000h ..   FLAC-compressed Data Frame(s)         ;uncompressed=930h*N bytes
...  ..   Deflate compressed Subchannel part    ;uncompressed=60h*N bytes
```

### Compression V5 "avhu" (A/V mixup with Huffman and FLAC or so)

This isn't used on CDROMs and details are unknown/untested. It does reportedly
exist in different versions, and does combine different compression methods
for audio and video data.

### Compression V4 format 3 (AV)

Unknown, maybe same/similar as "avhu".

### Compression V3-V4 secondary compression method (FLAC CDDA)

CHD source code claims that V3-V4 maps support "FLAC CDDA", but it doesn't
actually seem to support that (audio discs compressed with chdman v0.145 are
merely using Deflate).

## CHD Compression for CDROMs

### CDROM "cdzl" and "cdlz"

If the sector's ECC flag is set:

- Fix the 0Ch-byte Sync mark at [000h..00Bh]
- Fix the 114h-byte ECC data at [81Ch..92Fh] in relation to Mode at [00Fh]
- Fixing just means to overwrite those values (there's no XOR-filter or so).
- CHD doesn't filter EDC values, MM:SS:FF:Mode Sector headers, nor Subheaders.

The Size entry is 16bit (when N*990h<10000h) or 24bit (when N*990h>=10000h),
the size entry has no real purpose, however, it may be useful for:

- decompressing the subchannel part without decompressing the whole data part,
- and for using libraries that don't return the end of the compressed data part

### CDROM "cdfl"

There are no ECC flags (since Audio sectors don't have ECC).

There is no size entry (one must decompress the whole FLAC part to find the
begin of the Subchannel part).

The FLAC output is always stored in BIG-ENDIAN format (because CHD likes to use
big-endian for audio sectors, unlike formats like CUE/BIN).

### CDROM Subchannel data

The Data part and Subchannel part must be interleaved after decompression (to
form 990h-byte sectors with 930h+60h bytes). The CHD map's CRC is then computed
on that interleaved data.

Most CHD files use metadata `SUBTYPE:NONE` which means that the 60h-byte
subchannel data is simply zerofilled and one must replace it by default
Index/Position values (AFTER the above CRC check). The CHD metadata lacks
accurate info about Index values; the PREGAP part is supposedly meant to have
Index=0 and the remaining sectors Index=1).

Although CHD files can contain subchannel data, CHDMAN has very limited support
for creating such files (the most practical way seems to be to convert
CCD/IMG/SUB to TOC/BIN and then convert that to CHD format).

## CHD CDROM Sector Sizes

Decompressed CHD CDROM Sectors are always 990h bytes tall (930h+60h). However,
the Metadata TYPE/SUBTYPE entries may specify smaller sizes (corresponding to
the format of the original TOC/BIN or CUE/BIN image). CHD does arrange that
data as so:

```
000h  Sector Data                    (800h, 914h, 920h or 930h bytes)
...   Subchannel Data                (0 or 60h bytes)
...   Zeropadding to 990h-byte size  (0..190h bytes)
```

That is somewhat okay for V3/V4 files, but involves two design mistakes that
conflict with the V5 format:

- The ECC-Filter works only for 930h-byte sectors (920h does also contain ECC,
  but CHD can't filter that, resulting in very bad compression ratio)
- The last 60h-byte are supposed to be Deflate-compressed Subchannel Data (but
  800h..920h+60h sectors actually contain Zeropadding in that location)

Note: The CHD Map CRC checks are done on the above arrangement (including
zeropadding, and any prior ECC-unfiltering).

After the CRC check, one most relocate the Sector/Subchannel parts to their
actual locations (and replace zeropadding by actual Sync marks, header,
sub-header, ECC/EDC, and Subchannel data as needed).

## CHD Compression Methods

### Deflate

This is raw Deflate (despite of being called "zlib" in chd headers and source
code; there aren't any ZLIB headers nor Adler checksums). V1-V4 does
distinguish between "zlib" and "zlib+" (both are using normal Deflate) (V3/V4
are always using "zlib+") (the "+" does probably just mean that file was
compressed with improved compression ratio).

See: CDROM File Compression ZIP/GZIP/ZLIB (Inflate/Deflate)

### LZMA

This contains a raw LZMA bitstream (without .lzma or .lz headers). The LZMA
bitstream starts with 8 ignored bits, if Normalization occurs after last
compression code, then it will also end with 8 ignored bits (those ignored bits
aren't CHD-specific, they do also occur in other LZMA-based formats).

See: CDROM File Compression LZMA

### FLAC

The data consists of raw FLAC Frames (without FLAC file header or FLAC metadata
blocks), the format is always signed 16bit/stereo (NumChannels=2
SampleDepth=16), the sample rate is don't care for compression purposes (the
FLAC Frame headers have it set to 09h=44100Hz).

Each FLAC Frame starts with a 14bit Sync mark (3FFEh), and ends with 16bit CRC.
There are usually several FLAC frames per CHD hunk (one must decompress all
FLAC frames, until reaching the decompressed hunk size).

Each FLAC Frame contains Left samples, followed by Right samples. After
decompression, CHD does store them in interleaved form (L,R,L,R,etc.)

See: CDROM File Compression FLAC audio

### Huffman

This is using some custom CHD-specific Huffman compression.

```
decompress_chd_huffman_hunk:
 InitBitstream(src,BigEndianMsbFirst)                               ;-init
 codesizes[0..17h]=00h                     ;initially all unused    ;\
 codesizes[0]=GetBits(3)                   ;get first entry         ;
 i=GetBits(3)+1                            ;leading unused entries  ; small
@@small_tree_lop:                                                   ; tree
 val=GetBits(3)                                                     ;
 if val=07h then goto @@small_tree_done    ;trailing unused entries ;
 codesizes[i]=val, i=i+1                   ;apply entry             ;
 if i<18h then goto @@small_tree_lop                                ;
@@small_tree_done:                                                  ;
 nonlzh_explode_tree(codetree,codesizes,18h)                        ;/
 data=00h                                                           ;\
@@large_tree_lop:                                                   ;
 val=GetHuffCode(codetree)-1               ;using small tree codes  ; large
 if val>=00h then                                                   ; tree
   data=val, codesizes[i]=data, i=i+1                               ;
 else                                                               ;
   len=GetBits(3)+2                                                 ;
   if len=7+2 then len=GetBits(8)+7+2                               ;
   for n=1 to len, codesizes[i]=datal, i=i+1                        ;
 if i<100h then goto @@large_tree_lop                               ;
 nonlzh_explode_tree(codetree,codesizes,100h)                       ;/
 for n=1 to decompressed_size                                       ;\data
   [dst]=GetHuffCode(codetree), dst=dst+1  ;using large tree codes  ;/
```

## CHD Notes

### Track/Hunk Padding and Missing Index0 sectors

A normal CDROM contains a series of sectors. The CHD format is violating that
in several ways: It's removing Index0/Pregap sectors, and it's instead
inserting dummy/padding sectors between tracks.

```
Track        <---- Track1---------> <---- Track2---------> <--End-->
Section      Index0 IndexN TrackPad Index0 IndexN TrackPad HunkPad
Real Disc    Yes    Yes    -        Yes    Yes    -        -
CHD Header   -      Yes    Yes      -      Yes    Yes      -
CHD Data     -      Yes    Yes      -      Yes    Yes      Yes
```

That is, the critical parts are:

```
Index0/pregap:  Metadata PREGAP:sectors isn't stored in compressed data
Track padding:  Metadata FRAMES:sectors is rounded up to N*4 sectors
Hunk padding:   The last hunk is additionally rounded up to hunksize
```

Missing Index0 might be a problem if a disc contains nonzero data between
tracks (like audio discs with applause in Index0 periods).

Track padding is total nonsense. The final hunk padding makes sense (but
confusingly that extra padding isn't included in the uncompressed size entry in
CHD header).

### Parent references

Parent files are only used for writeable media like harddisks. The idea is to
store the original installation and operating system in a readonly Parent file,
and to store changes that file in a writeable Child file.

Unknown what determines which parent belongs to which child, and if parents can
be nested with other grandparents. Anyways, Parents aren't needed for CDROMs
(except, one could theoretically store CDROM patches in child files).

### Self references

This can be used to reference to another identical hunk in the same file (eg.
zerofilled sectors or other duplicated data). There are some restrictions for
CDROMs: Data sector headers contain increasing sector numbers, so there won't
be any identical sectors. However, Audio sectors can be identical (unless they
are stored with subchannel info, which does also contain increasing sector
numbers).

### Mini

Mini is only used in V3/V4 maps. It does apparently store the "data" directly
in the 8-byte Map offset field.

XXX Unknown what kind of "data" that is (probably "normal compressed data",
that happens to be 8 bytes or smaller).

Mini isn't used in V5 because the compressed V5 map doesn't contain any offset
fields (and things like zerofilled sectors could be as well encoded as Self
instead of Mini).

### CHDMAN versions

CHD files can (cannot) be generated with the CHDMAN.EXE tool:

```
chdman hdr meta  features/requirements/bugs/quirks/failures...
v0.58  -   -     -   ;-CHD didn't exist in older MAME versions
v0.59  V1  -     -   ;\
v0.71  V2  -     -   ; supports harddisk CHD files only, not cdrom
v0.78  V3  xxxx  -   ;/
v0.81  V3  CHCD  bad ;-crashes after creating the CHD file header
v0.90  V3  CHCD  ok  ;\
v0.110 V3  CHCD  ok  ; requires cdrdao TOC/BIN as input (CUE/BIN does crash)
v0.111 V3  CHTR  ok  ; (warning: BIN filenames may not contain space chars!)
v0.112 V3  CHTR  bug ;    ;\works, but compression is somewhat bugged (files
v0.118 V3  CHTR  bug ;    ;/are BIGGER instead of SMALLER after compression)
v0.120 V3  CHTR  ok  ;
v0.130 V3  CHTR  ok  ;
v0.131 V4  CHTR  ok  ;/
v0.140 V4  CHT2  ok  ;\requires "unicows.dll" (=Quintessential Media Player)
v0.145 V4  CHT2  ok  ;/
v0.146 V5  CHT2  bad ;\says output file already exists (crashes on -f force)
v0.154 V5  CHT2  bad ;/
v0.155 V5  CHT2  bad ;\crashes instantly (shortly before CreateEventW)
v0.160 V5  CHT2  bad ;/
v0.161 V5  CHT2  bad ;\says output file already exists (crashes on -f force)
v0.169 V5  CHT2  bad ;/
v0.170 V5  CHT2  bad ;\missing KERNEL32.DLL:AddVectoredExceptionHandler
v0.217 V5  CHT2  bad ;/
v0.218 V5  CHT2  bad ;\requires "newer version of windows" (64bit)
v0.247 V5  CHT2  bad ;/
```

Note: The compression tool was originally called HDCOMP (V1/V2), and later
renamed to CHDMAN (V3/V4/V5).

### References

CHD source code (see files cdrom.\*, chd\*.\*, etc):
https://github.com/mamedev/mame/tree/master/src/lib/util

CHDMAN commandline tool for generating chd files:
https://github.com/mamedev/mame/blob/master/src/tools/chdman.cpp

CHD decompression clone with useful comments:
https://github.com/SnowflakePowered/chd-rs/tree/master/chd-rs/src

CHD format reverse-engineering thread:
http://www.psxdev.net/forum/viewtopic.php?f=70&t=3980
