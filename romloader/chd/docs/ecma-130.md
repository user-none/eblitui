# ECMA-130: Data interchange on read-only 120 mm optical data disks (CD-ROM)

Source: https://ecma-international.org/wp-content/uploads/ECMA-130_2nd_edition_june_1996.pdf

Retrieved: 2026-12-17

Second edition, June 1996. This file contains clause 14 (Sectors of a Digital
Data Track) and Annex A (Error correction encoding by RSPC). The figures and
equations are transcribed from the PDF pages into ASCII. Notation used here:

- `alpha^25` is alpha to the power 25.
- `N_P`, `M_P`, `N_Q`, `M_Q`, `V_P`, `V_Q`, `H_P`, `H_Q` are N, M, V and H with
  subscript P or Q.
- `GF(2^8)` is the Galois field with 256 elements.

## 14 Sectors of a Digital Data Track

The digital data to be recorded in an Information Track shall be represented by
8-bit bytes and grouped into Sectors. A Sector is the smallest addressable part
of the information area that can be accessed independently. The number of
Sectors of an Information Track is variable. It depends on the amount of
information to be recorded in the Information Track.

A Sector shall comprise 2352 bytes and have the following layouts depending on
the setting of the Sector Mode byte. In the following figures the byte
positions are numbered starting with 0. Position 0 corresponds to the first
byte of a Sector. Digits in parentheses denote the contents of bytes expressed
in hexadecimal notation.

Figure 10 - Sector Mode (00)

```
Positions    Size        Field
0 - 11       12 bytes    Sync
12 - 14      3 bytes     Header: Sector Address
15           1 byte      Header: Mode (00)
16 - 2351    2336 bytes  (00)-bytes
```

Figure 11 - Sector Mode (01)

```
Positions    Size        Field
0 - 11       12 bytes    Sync
12 - 14      3 bytes     Header: Sector Address
15           1 byte      Header: Mode (01)
16 - 2063    2048 bytes  User Data
2064 - 2067  4 bytes     EDC
2068 - 2075  8 bytes     Intermediate
2076 - 2247  172 bytes   P-Parity
2248 - 2351  104 bytes   Q-Parity
```

Figure 12 - Sector Mode (02)

```
Positions    Size        Field
0 - 11       12 bytes    Sync
12 - 14      3 bytes     Header: Sector Address
15           1 byte      Header: Mode (02)
16 - 2351    2336 bytes  User Data
```

### 14.1 Sync field

The Sync field shall consist of 12 bytes recorded in byte positions 0 to 11:

- 1 (00) byte
- 10 (FF) bytes
- 1 (00) byte

### 14.2 Header field

The Header field shall consist of 4 bytes:

a) a Sector Address of 3 bytes.

If the Lead-in Area contains a Digital Data Track, the Sector Address of the
Headers in this area shall contain the Physical Address of the Sector expressed
in terms of the relative time elapsed since the beginning of the Lead-in Area.

- byte 12 shall be set to the contents of the MIN field, to which the value
  (A0) has been added. For example, (03) becomes (A3),
- byte 13 shall be set to the contents of the SEC field,
- byte 14 shall be set to the contents of the FRAC field.

These three fields are part of the q-channel of a Section in the Lead-in Area
(see 22.3.3.3 and 22.3.4.4).

The Sector Addresses in the user Data Area and, if the Lead-out Area contains a
Digital Data Track, those in the Lead-out Area, shall contain the Physical
Address of the Sector expressed in absolute time elapsed since the beginning of
the User Data Area (see clause 21).

- byte 12 shall be set to the contents of the A-MIN field,
- byte 13 shall be set to the contents of the A-SEC field,
- byte 14 shall be set to the contents of the A-FRAC field.

These three fields are part of the q-channel (see 22.3.3.5) of a Section (see
clause 18) that comes out of the 8-to-14 encoder at the moment at which the
Sync of the Sector enters the scrambler. The time in the Header shall be given
with an accuracy of +/- 1 s (see clause 21). This tolerance takes care of the
delay caused by the CIRC (see annex C) and possibly other storage registers.
The length of these delays is of the order of 30 ms, i.e. the recording length
of one Sector on the disk.

b) a Sector Mode byte in byte position 15. The setting of this byte shall be as
follows:

- If set to (00): This shall mean that all bytes in positions 16 to 2351 of the
  Sector are set to (00).
- If set to (01): This shall mean that all bytes in positions 16 to 2063 are
  user data bytes and that the bytes in positions 2064 to 2351 are set
  according to 14.3 to 14.6 below. Thus the user data is protected by EDC, ECC
  and CIRC.
- If set to (02): This shall mean that all bytes in positions 16 to 2351 are
  user data bytes. Thus the user data is protected by CIRC only.

### 14.3 EDC field

The EDC field shall consist of 4 bytes recorded in positions 2064 to 2067. The
error detection code shall be a 32-bit CRC applied on bytes 0 to 2063. The
least significant bit of a data byte is used first. The EDC codeword must be
divisible by the check polynomial:

```
P(x) = (x^16 + x^15 + x^2 + 1) . (x^16 + x^2 + x + 1)
```

The least significant parity bit (x^0) is stored in the most significant bit
position of byte 2067.

### 14.4 Intermediate field

The Intermediate field shall consist of 8 (00)-bytes recorded in positions 2068
to 2075.

### 14.5 P-Parity field

The P-parity field shall consist of 172 bytes in positions 2076 to 2247
computed on bytes 12 to 2075 as specified in annex A.

### 14.6 Q-Parity field

The Q-parity field shall consist of 104 bytes in positions 2248 to 2351
computed on bytes 12 to 2247 as specified in annex A.

## Annex A (normative) Error correction encoding by RSPC

### A.1 General

The error correction encoding of the Sector is carried out by a Reed-Solomon
Product-like Code (RSPC).

### A.2 Input

Bytes 12 to 2075 of each Sector (see clause 14) are input to the RSPC encoder.
These input bytes and bytes 2076 to 2351 in the parity fields are ordered in
1170 words of two 8-bit bytes each for the RSPC only. Each word S consists of
two bytes B, one in the position of the most significant byte (MSB) and one in
the position of the least significant byte (LSB). The n-th word consists of the
following bytes:

```
S(n) = MSB [B(2n + 13)] + LSB [B(2n + 12)]
```

with n = 0 to 1169.

The RSPC, operating on bytes, is applied twice, once to the codeword consisting
of the MSBs, once to the codeword consisting of the LSBs. The number of a byte
in each application of the RSPC is equal to the number of the word of which it
is a part.

### A.3 Encoding

The RSPC is a product code over GF(2^8) producing P- and Q-parity bytes. The
GF(2^8) field is generated by the primitive polynomial

```
P(x) = x^8 + x^4 + x^3 + x^2 + 1
```

The primitive element alpha of GF(2^8) is

```
alpha = (00000010)
```

where the right-most bit is the least significant bit.

The following description is the same for the MSB and for the LSB. Each set of
bytes is arranged in the following matrix (figure 95-0204-A). Rows are M_P,
columns are N_P. Each P-vector runs down a column; each Q-vector runs along a
diagonal.

```
            N_P:  0     1     2    ...    40    41    42
M_P   0         0000  0001  0002   ...  0040  0041  0042   \
      1         0043  0044  0045   ...  0083  0084  0085    |
      2         0086  0087  0088   ...  0126  0127  0128    | Header
      3         0129  0130  0131   ...  0169  0170  0171    | + User Data
      4         0172  0173  0174   ...  0212  0213  0214    | + Part of
      ...                                                   | Auxiliary Data
      22        0946  0947  0948   ...  0986  0987  0988    |
      23        0989  0990  0991   ...  1029  1030  1031   /
      24        1032  1033  1034   ...  1072  1073  1074   \ P-PARITY
      25        1075  1076  1077   ...  1115  1116  1117   /
      26        1118  1119  1120   ...  1143                \ Q-PARITY
      27        1144  1145  1146   ...  1169                / (columns 0 to 25)
```

The 43 columns are denoted P-vectors which are (26, 24) Reed-Solomon code words
over GF(2^8). The N_P-th vector contains the following bytes.

```
        | S(43 * 0  + N_P) |
        | S(43 * 1  + N_P) |
        | S(43 * 2  + N_P) |
        | S(43 * 3  + N_P) |
        | ...              |
V_P  =  | S(43 * M_P + N_P) |
        | ...              |
        | S(43 * 22 + N_P) |
        | S(43 * 23 + N_P) |
        | S(43 * 24 + N_P) |   P-parity byte
        | S(43 * 25 + N_P) |   P-parity byte
```

where:

- N_P = 0, 1, 2, ..., 42
- M_P = 0, 1, 2, ..., 25

The two P-parity bytes calculated over the 24 bytes are added at the end of the
vector. V_P satisfies the equation

```
H_P x V_P = 0
```

where the parity check matrix H_P is:

```
        | 1         1         ...  1        1 |
H_P  =  | alpha^25  alpha^24  ...  alpha^1  1 |
```

The 26 diagonals of the matrix are the Q-vectors which are (45, 43)
Reed-Solomon code words over GF(2^8). When the Q-vectors are written as rows,
the following matrix is obtained for the set of bytes (figure 95-0205-A).

```
           M_Q:  0     1     2    ...    40    41    42      Q0    Q1
N_Q   0        0000  0044  0088   ...  0642  0686  0730    1118  1144
      1        0043  0087  0131   ...  0685  0729  0773    1119  1145
      2        0086  0130  0174   ...  0728  0772  0816    1120  1146
      3        0129  0173  0217   ...  0771  0815  0859    1121  1147
      4        0172  0216  0260   ...  0814  0858  0902    1122  1148
      ...
      22       0946  0990  1034   ...  0470  0514  0558    1140  1166
      23       0989  1033  1077   ...  0513  0557  0601    1141  1167
      24       1032  1076  0002   ...  0556  0600  0644    1142  1168
      25       1075  0001  0045   ...  0599  0643  0687    1143  1169
```

The printed figure shows 0147 for N_Q = 2, M_Q = 2 and 0137 for N_Q = 3,
M_Q = 1. The values above (0174 and 0173) are the ones given by the Q-vector
definition below.

The N_Q-th Q-vector contains the following bytes.

```
        | S(44 * 0  + 43 * N_Q) |
        | S(44 * 1  + 43 * N_Q) |
        | S(44 * 2  + 43 * N_Q) |
        | ...                   |
V_Q  =  | S(44 * M_Q + 43 * N_Q) |
        | ...                   |
        | S(44 * 41 + 43 * N_Q) |
        | S(44 * 42 + 43 * N_Q) |
        | S(43 * 26 + N_Q)      |   Q-parity byte
        | S(44 * 26 + N_Q)      |   Q-parity byte
```

where:

- N_Q = 0, 1, 2, ..., 25
- M_Q = 0, 1, 2, ..., 42

(44 * M_Q + 43 * N_Q) shall be calculated modulo 1118. The two Q-parity bytes
calculated over the 43 bytes are added at the end of the vector. V_Q satisfies
the equation

```
H_Q x V_Q = 0
```

where the parity check matrix H_Q is:

```
        | 1         1         ...  1        1 |
H_Q  =  | alpha^44  alpha^43  ...  alpha^1  1 |
```

The printed equation labels this matrix N_Q; the text above it names it H_Q.

### A.4 Output

Bytes 0 to 2075 of the Sector are unaltered at the output of the RSPC. Bytes
2076 to 2351 of the Sector are filled with the parity bytes of words 1032 to
1169 according to the rule given in A.2. The LSB of word 1032 is recorded in
byte 2076, the MSB of word 1169 in byte 2351 of the Sector.
