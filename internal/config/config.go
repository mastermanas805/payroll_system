package config

import "os"

// Config is process configuration read from the environment, with sane
// local-dev defaults so `go run ./cmd/payroll` works with zero setup.
type Config struct {
	DBPath        string
	MigrationsDir string
	JWTSecret     []byte
	HTTPAddr      string
}

func Load() Config {
	return Config{
		DBPath:        getEnv("PAYROLL_DB_PATH", "payroll.db"),
		MigrationsDir: getEnv("PAYROLL_MIGRATIONS_DIR", "migrations"),
		JWTSecret:     []byte(getEnv("PAYROLL_JWT_SECRET", "dev-secret-change-me")),
		HTTPAddr:      getEnv("PAYROLL_HTTP_ADDR", ":8080"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
