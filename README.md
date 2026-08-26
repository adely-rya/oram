# oram
A library of Oblivious RAM (e.g., Path ORAM)

[![Go](https://github.com/XXXX-2/oram/actions/workflows/go.yml/badge.svg)](https://github.com/XXXX-2/oram/actions/workflows/go.yml)

## Goal

- **Security:** Constant-time implementation
- **Polymorphism:** Support for a wide range of use cases with a simple implementation

## Test

```sh
go test
```

## Benchmark

```sh
cd bench
go test -bench . -benchtime 5x
```

## Disclaimer

This library is a research prototype and is not intended for production use.
