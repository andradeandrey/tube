#!/bin/sh
# Gera os binários de release em dist/. Uso: ./build.sh v0.2.0
set -eu
V="${1:?uso: ./build.sh <versão>}"
rm -rf dist && mkdir dist
for alvo in linux/amd64 linux/arm64 linux/arm/7 linux/arm/6 linux/riscv64 darwin/arm64 darwin/amd64 windows/amd64 windows/arm64 freebsd/amd64; do
	os=$(echo "$alvo" | cut -d/ -f1)
	arq=$(echo "$alvo" | cut -d/ -f2)
	arm=$(echo "$alvo" | cut -d/ -f3)
	nome="tube-$V-$os-$arq"
	[ -n "$arm" ] && nome="tube-$V-$os-armv$arm"
	[ "$os" = windows ] && nome="$nome.exe"
	GOOS=$os GOARCH=$arq GOARM=$arm CGO_ENABLED=0 GOFLAGS=-mod=readonly GOWORK=off \
		go build -trimpath -ldflags "-s -w -buildid=" -o "dist/$nome" ./cmd/tube
	echo "$nome"
done
(cd dist && shasum -a 256 tube-* > SHA256SUMS)
