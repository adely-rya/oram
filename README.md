# oram

[![Go](https://github.com/akakou/oram/actions/workflows/go.yml/badge.svg)](https://github.com/akakou/oram/actions/workflows/go.yml)

日本語の後に英語版があります。 / English follows the Japanese.

## 日本語

木構造の ORAM を Go で作るための部品集です。

すべての木構造の ORAM が必要とし、どの ORAM でも同じ意味を持つもの(保存、
暗号化、オブリビアスなアルゴリズム、バケットの木の番号の計算)だけをここに
置きます。具体的な ORAM(Path ORAM、SONIC、EnigMap など)はこの上に作り、
バケットの形式・stash・退避の規則はそれぞれの ORAM 側が持ちます。

### 目標

- **安全性:** 定数時間の実装。メモリへのアクセスが秘密のデータに依存しない。
- **多様性:** 少数の単純な共通部品から、さまざまな ORAM を組み立てられる。

### パッケージ

| パッケージ | 内容 |
|---|---|
| `core` | 固定長バイト列のレコード(`Store`:`Memory`、`File`)、ライブラリで唯一の暗号化の層(`Seal`)、型付きのアクセス(`IO[T]` と `Codec[T]`)。`core/storetest` はすべての `Store` が守る約束を検査する。 |
| `ct` | 定数時間のプリミティブ。0/1 の `Bit` で動く 64 ビット単位の比較と選択。 |
| `obliv` | 任意の要素型に使えるオブリビアスな `Sort`(ビトニック)、`Compact`(ORCompact)、`Shuffle`(ORShuffle)。逐次でも並列(`Threads` オプション)でも動く。 |
| `rng` | 高速な CSPRNG(ChaCha8。seed は `crypto/rand` から1回だけ取る)。 |
| `tree` | バケットの完全二分木の番号の計算。パス、深さ、部分木、ブロックをパスに沿ってどこまで深く置けるかを、すべてビットシフトで求める。 |
| `ballsbins` | 玉を箱に投げたときの1つの箱の数の上限(確率 2^-λ でしか超えない最小の容量)。固定容量のバッファの大きさを公開された個数だけで決めるのに使う(Snoopy の LB のパディング、SONIC の退避)。 |
| `omap/twotier` | オブリビアスな2段のハッシュ表(Chan ら, ASIACRYPT 2017 §3)。Snoopy の subORAM と SONIC の PMCHAIN の位置マップが使う。PMCHAIN の位置マップ走査には専用の `CounterScan` があり、`GOEXPERIMENT=simd` でビルドすると AVX2 のある CPU で AVX2 を使う(どちらを使うかは `CounterScanKernel()`)。 |

依存は下向きだけです。

```
omap/twotier
   |     \
 obliv    |   rng   core (Store <- Sealed <- IO[T])   tree   ballsbins
     \    |
       ct
```

`obliv` は乱数を小さなインターフェース(`*rng.Rand` が満たす)で受け取るので、
`rng` を import しません。

#### ライブラリに入れるものの基準

(1) 私たちが作るすべての木構造 ORAM で意味が同じ、(2) 方針の選択を含まない、
(3) 間違えるとすべての ORAM の安全性が壊れる、の3つを満たすものだけを入れます。
バケットでいえば、**置き場所**(木のどこにあり、どのレコードに入っているか)は
共通で、**中身と読み方**(Path ORAM は Z 個を全部読む、Ring ORAM や SONIC は
メタデータ付きの Z+S スロットから1つだけ読む)は各 ORAM 側に属します。

### Store の使い方

ORAM は `core.Store` か `core.IO[T]` だけを相手に書きます。レコードをどこに置くか、
暗号化するかどうかは、Store を組み立てる1か所で決まります。

```go
// 開発: 平文のメモリ。
var s core.Store = core.NewMemory(n, size)

// 評価: 同じレコードを暗号化する。変わるのは組み立てだけ。
key, _ := core.NewSealer(k, core.Nonce192)
s, _ = core.Seal(core.NewMemory(n, key.SealedRecordSize(size)), key, domain)
```

暗号は XChaCha20-Poly1305(`Nonce192`、既定)か ChaCha20-Poly1305(`Nonce96`、
1レコードあたり 12 バイト小さい)です。書き込みのたびに新しい乱数の nonce を使い、
追加データで各暗号文を Store(`domain`)とレコード番号に結び付けます。`Nonce96` では
1つの鍵で暗号化できるのは 2^32 回までで(NIST SP 800-38D §8.3)、鍵を共有する
すべての Store で共有する `Sealer` がこれを強制します。同じレコードの古い暗号文への
差し戻し(ロールバック)は検知しません(semi-honest の脅威モデル)。

### テスト

```sh
go test ./...
go test -race ./...
go vet ./...
GOEXPERIMENT=simd go test ./omap/twotier   # AVX2 の走査カーネルも試す(AVX2 のある CPU で)
```

定数時間の関数は、コンパイル後のコードでも検査します。計測するすべての
アーキテクチャで実行してください。

```sh
tools/ctcheck.sh ./ct 'ct\.Bit\.Mask$' 'ct\.Not$' 'ct\.IsZero$' 'ct\.Eq$' 'ct\.Less$' 'ct\.Select$'
tools/ctcheck.sh ./tree 'tree\.Tree\.Node$' 'tree\.Tree\.Subtree$' 'tree\.Tree\.CommonDepth$' 'tree\.Node\.Depth$'
GOARCH=amd64 tools/ctcheck.sh ./ct 'ct\.Eq$'   # 別のアーキテクチャでも確かめる
```

### ベンチマーク

```sh
go test -run '^$' -bench . ./obliv ./core
```

### 状況

このブランチは旧ライブラリ(`core.IO`、`storage`、`security/encrypt`、
`oram/pathoram` など)を置き換えるもので、旧版は `develop` の履歴に残っています。
Path ORAM は、これらの部品の上に作る実装として戻す予定です。

### 注意

このライブラリは研究用の試作であり、実運用を意図したものではありません。

---

## English

Building blocks for tree-based Oblivious RAM in Go.

This library holds what every tree-based ORAM needs and means the same
thing in all of them: storage, encryption, oblivious algorithms and the
arithmetic of the bucket tree. Concrete ORAMs (Path ORAM, SONIC, EnigMap,
...) are built on top of it and keep their own bucket formats, stashes and
eviction rules.

### Goals

- **Security:** constant-time implementation; memory accesses never depend
  on secret data.
- **Polymorphism:** a wide range of ORAMs from a small set of simple,
  shared parts.

### Packages

| Package | What it provides |
|---|---|
| `core` | Fixed-size byte records (`Store`: `Memory`, `File`), the library's only encryption layer (`Seal`), and typed access (`IO[T]` with a `Codec[T]`). `core/storetest` checks the contract every `Store` keeps. |
| `ct` | Constant-time primitives: comparisons and selects on 64-bit words driven by a 0/1 `Bit`. |
| `obliv` | Oblivious `Sort` (bitonic), `Compact` (ORCompact) and `Shuffle` (ORShuffle) for any element type, serial or parallel (`Threads` option). |
| `rng` | A fast CSPRNG (ChaCha8, seeded once from `crypto/rand`). |
| `tree` | Index arithmetic of the complete binary bucket tree: paths, depths, subtrees and how deep a block can go along a path, all by bit shifts. |
| `ballsbins` | Bound on the load of balls thrown into bins (the smallest capacity no bin exceeds except with probability 2^-λ). Sizes fixed-capacity buffers from public counts only (Snoopy's load-balancer padding, SONIC's eviction). |
| `omap/twotier` | Oblivious two-tier hash table (Chan et al., ASIACRYPT 2017, §3), used by Snoopy's subORAM and SONIC's PMCHAIN position map. PMCHAIN's position map scan has a dedicated `CounterScan`, which uses AVX2 on CPUs that have it when built with `GOEXPERIMENT=simd` (`CounterScanKernel()` says which). |

Dependencies point downwards only:

```
omap/twotier
   |     \
 obliv    |   rng   core (Store <- Sealed <- IO[T])   tree   ballsbins
     \    |
       ct
```

`obliv` takes its randomness through a small interface that `*rng.Rand`
satisfies, so it does not import `rng`.

#### What belongs here, and what does not

A part belongs in this library only if it (1) means the same thing in every
tree-based ORAM we build, (2) involves no policy choice, and (3) would break
the security of all of them if written wrongly. For a bucket, its *place*
(where it sits in the tree, which records hold it) is shared; its *contents
and access rule* (Z blocks read in full in Path ORAM; Z+S slots with
metadata, one slot read per access, in Ring ORAM and SONIC) belong to each
ORAM.

### Using a store

An ORAM is written against `core.Store` or `core.IO[T]` only. Where the
records live and whether they are encrypted is decided once, where the
store is built:

```go
// Development: plain memory.
var s core.Store = core.NewMemory(n, size)

// Evaluation: the same records, encrypted. Only the construction changes.
key, _ := core.NewSealer(k, core.Nonce192)
s, _ = core.Seal(core.NewMemory(n, key.SealedRecordSize(size)), key, domain)
```

Encryption is XChaCha20-Poly1305 (`Nonce192`, default) or ChaCha20-Poly1305
(`Nonce96`, 12 bytes smaller per record). Every write uses a fresh random
nonce, and the additional data binds each ciphertext to its store
(`domain`) and record index. With `Nonce96` a key may seal at most 2^32
records (NIST SP 800-38D §8.3); the `Sealer`, shared by all stores under a
key, enforces this. Rollback to an older ciphertext of the same record is
not detected (semi-honest threat model).

### Test

```sh
go test ./...
go test -race ./...
go vet ./...
GOEXPERIMENT=simd go test ./omap/twotier   # also tests the AVX2 scan kernel (on a CPU with AVX2)
```

Constant-time functions are also checked on the compiled code. Run this on
every architecture you measure on:

```sh
tools/ctcheck.sh ./ct 'ct\.Bit\.Mask$' 'ct\.Not$' 'ct\.IsZero$' 'ct\.Eq$' 'ct\.Less$' 'ct\.Select$'
tools/ctcheck.sh ./tree 'tree\.Tree\.Node$' 'tree\.Tree\.Subtree$' 'tree\.Tree\.CommonDepth$' 'tree\.Node\.Depth$'
GOARCH=amd64 tools/ctcheck.sh ./ct 'ct\.Eq$'   # cross-check another architecture
```

### Benchmark

```sh
go test -run '^$' -bench . ./obliv ./core
```

### Status

This branch replaces the earlier library (`core.IO`, `storage`,
`security/encrypt`, `oram/pathoram`, ...), which remains in the history of
`develop`. Path ORAM will return as an implementation built on these parts.

### Disclaimer

This library is a research prototype and is not intended for production use.
