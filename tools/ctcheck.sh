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
set -euo pipefail

pkg=$1
shift

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go test -c -o "$tmp/test.bin" "$pkg"
arch=$(go env GOARCH)

# A condition on the mnemonic, the 4th field of a go tool objdump line
# (file:line, address, bytes, mnemonic, operands). objdump prints Intel
# names on amd64 (JE, JA, JB, JL, ...), not the Go assembler's (JEQ, JHI,
# JCS, JLT, ...), and CBZW/CBNZW on arm64, so do not match a list of
# Go-syntax names.
case "$arch" in
amd64)
	# Every J* but JMP, which is unconditional and allowed.
	cond='$4 ~ /^J/ && $4 != "JMP"'
	;;
arm64)
	cond='$4 ~ /^(B(EQ|NE|CS|HS|CC|LO|MI|PL|VS|VC|HI|LS|GE|LT|GT|LE)|CBN?ZW?|TBN?Z)$/'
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
	hits=$(awk "$cond" <<<"$dis")
	if [[ -n "$hits" ]]; then
		echo "BRANCH   $fn"
		sed 's/^/    /' <<<"$hits"
		status=1
	else
		echo "ok       $fn"
	fi
done
exit $status
