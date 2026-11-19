#!/usr/bin/env bash
# ctcheck.sh — fail if a function that must be branch-free contains a
# conditional branch in the compiled machine code.
#
# The Go compiler gives no guarantee that mask arithmetic stays
# branch-free, so we check the actual output of the compiler on the
# architecture we are building for (amd64 on the server / CVM, arm64 on
# the Mac). Run it on every architecture you will measure on.
#
# Usage: tools/ctcheck.sh <package-dir> <func-regexp>...
#   e.g. tools/ctcheck.sh ./ct 'ct\.Eq$' 'ct\.Less$'
#
# Only scalar functions belong here. Functions that loop over a slice
# necessarily branch on the (public) length and on bounds checks; those
# are reviewed by hand instead.
#
# ctcheck.sh — 分岐があってはならない関数の、コンパイル後の機械語に条件分岐が
# あれば失敗する。
#
# Go のコンパイラは、マスク演算が分岐の無いまま保たれることを保証しないので、
# ビルド対象のアーキテクチャ(サーバと CVM は amd64、Mac は arm64)で実際に
# 出力されたコードを検査する。計測するすべてのアーキテクチャで実行すること。
#
# 使い方は上のとおり。
#
# ここに渡すのはスカラーの関数だけにすること。スライスを回す関数は、(公開値の)
# 長さや範囲検査で必ず分岐するので、人の目で確認する。
set -euo pipefail

pkg=$1
shift

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go test -c -o "$tmp/test.bin" "$pkg"
arch=$(go env GOARCH)

case "$arch" in
amd64)
	# Go-syntax Jcc mnemonics. Plain JMP is unconditional and allowed.
	# Go 記法の条件ジャンプ命令。無条件の JMP は許す。
	cond='\b(JEQ|JNE|JCS|JCC|JLS|JHI|JLT|JGE|JLE|JGT|JMI|JPL|JOS|JOC|JPS|JPC)\b'
	;;
arm64)
	cond='\b(BEQ|BNE|BCS|BHS|BCC|BLO|BMI|BPL|BVS|BVC|BHI|BLS|BGE|BLT|BGT|BLE|CBZ|CBNZ|TBZ|TBNZ)\b'
	;;
*)
	echo "ctcheck: unsupported GOARCH=$arch" >&2
	exit 2
	;;
esac

status=0
for fn in "$@"; do
	dis=$(go tool objdump -s "$fn" "$tmp/test.bin")
	if [[ -z "$dis" ]]; then
		echo "MISSING  $fn  (symbol not in binary — is it listed in branchFree?)"
		status=1
		continue
	fi
	# The function prologue may contain a stack-growth check
	# (compare SP, conditional branch to morestack). Leaf functions
	# that need no stack have none; if one appears it is reported
	# so that a human can confirm it targets runtime.morestack.
	# 関数の先頭には、スタック拡張の検査(SP を比べて morestack へ条件分岐)が
	# 入ることがある。スタックを使わない末端の関数には無い。現れた場合は報告し、
	# 分岐先が runtime.morestack であることを人が確認する。
	hits=$(grep -E "$cond" <<<"$dis" || true)
	if [[ -n "$hits" ]]; then
		echo "BRANCH   $fn"
		sed 's/^/    /' <<<"$hits"
		status=1
	else
		echo "ok       $fn"
	fi
done
exit $status
