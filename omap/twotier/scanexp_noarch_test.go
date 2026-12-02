//go:build !(goexperiment.simd && amd64)

package twotier

func addArchVariants(map[string]func(*scanEnv, *soaTable)) {}
func archVariants() map[string]func(*scanEnv, *soaTable)  { return nil }
