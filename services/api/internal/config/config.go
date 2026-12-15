// Package config loads services/api runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings for the core API.
type Config struct {
	Port        int
	MetricsPort int // internal Prometheus listener; 0 disables
	LogLevel    string

	DatabaseURL string

	KeycloakIssuerURL string
	KeycloakJWKSURL   string
	KeycloakAudience  string

	StorageProvider  string
	S3Endpoint       string
	S3PublicEndpoint string
	S3Region         string
	S3Bucket         string
	S3UsePathStyle   bool
	SignedURLTTL     time.Duration

	OCRServiceURL      string
	CORSAllowedOrigins []string

	MigrateOnStart      bool
	S3AccessKey         string
	S3SecretKey         string
	StorageEnsureBucket bool

	MediaFormat    string
	ImageMaxEdge   int
	ImageQuality   int
	UploadMaxBytes int64

	FXProviderURL string

	KeycloakRealm        string
	KeycloakAdminBaseURL string
	AdminClientID        string
	AdminClientSecret    string

	OCRInternalToken string
	OCRClientTimeout time.Duration
	ScanWorkers      int

	ExportTTL             time.Duration
	RecurringFutureMonths int
	JanitorInterval       time.Duration
	OrphanUploadAge       time.Duration
	ScanRetention         time.Duration
}

// Load reads configuration from the environment, applying local-dev defaults.
func Load() (Config, error) {
	port, err := intEnv("API_PORT", 8080)
	if err != nil {
		return Config{}, err
	}
	metricsPort, err := intEnv("METRICS_PORT", 9090)
	if err != nil {
		return Config{}, err
	}
	ttl, err := durationEnv("SIGNED_URL_TTL", 5*time.Minute)
	if err != nil {
		return Config{}, err
	}
	pathStyle, err := boolEnv("S3_USE_PATH_STYLE", true)
	if err != nil {
		return Config{}, err
	}

	migrate, err := boolEnv("MIGRATE_ON_START", true)
	if err != nil {
		return Config{}, err
	}
	ensure, err := boolEnv("STORAGE_ENSURE_BUCKET", false)
	if err != nil {
		return Config{}, err
	}
	maxEdge, err := intEnv("IMAGE_MAX_EDGE_PX", 1600)
	if err != nil {
		return Config{}, err
	}
	quality, err := intEnv("IMAGE_QUALITY", 78)
	if err != nil {
		return Config{}, err
	}
	maxBytes, err := intEnv("UPLOAD_MAX_BYTES", 25<<20)
	if err != nil {
		return Config{}, err
	}
	exportTTL, err := durationEnv("EXPORT_TTL", 7*24*time.Hour)
	if err != nil {
		return Config{}, err
	}
	future, err := intEnv("RECURRING_FUTURE_MONTHS", 1)
	if err != nil {
		return Config{}, err
	}
	janitor, err := durationEnv("JANITOR_INTERVAL", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}
	scanRetention, err := durationEnv("SCAN_RETENTION", 30*24*time.Hour)
	if err != nil {
		return Config{}, err
	}
	orphanAge, err := durationEnv("ORPHAN_UPLOAD_AGE", 24*time.Hour)
	if err != nil {
		return Config{}, err
	}

	ocrTimeout, err := durationEnv("OCR_CLIENT_TIMEOUT", 330*time.Second)
	if err != nil {
		return Config{}, err
	}
	workers, err := intEnv("SCAN_WORKERS", 1)
	if err != nil {
		return Config{}, err
	}

	return Config{
		OCRInternalToken:      str("OCR_INTERNAL_TOKEN", ""),
		OCRClientTimeout:      ocrTimeout,
		ScanWorkers:           workers,
		MigrateOnStart:        migrate,
		S3AccessKey:           str("S3_ACCESS_KEY", ""),
		S3SecretKey:           str("S3_SECRET_KEY", ""),
		StorageEnsureBucket:   ensure,
		MediaFormat:           str("MEDIA_FORMAT", "webp"),
		ImageMaxEdge:          maxEdge,
		ImageQuality:          quality,
		UploadMaxBytes:        int64(maxBytes),
		FXProviderURL:         str("FX_PROVIDER_URL", "https://api.frankfurter.dev/v1"),
		KeycloakRealm:         str("KEYCLOAK_REALM", "folio"),
		KeycloakAdminBaseURL:  str("KEYCLOAK_ADMIN_BASE_URL", "http://localhost:8180"),
		AdminClientID:         str("FOLIO_API_ADMIN_CLIENT_ID", "folio-api-admin"),
		AdminClientSecret:     str("FOLIO_API_ADMIN_CLIENT_SECRET", ""),
		ExportTTL:             exportTTL,
		RecurringFutureMonths: future,
		JanitorInterval:       janitor,
		OrphanUploadAge:       orphanAge,
		ScanRetention:         scanRetention,
		Port:                  port,
		MetricsPort:           metricsPort,
		LogLevel:              str("API_LOG_LEVEL", "info"),
		DatabaseURL:           str("DATABASE_URL", ""),
		KeycloakIssuerURL:     str("KEYCLOAK_ISSUER_URL", "http://localhost:8180/realms/folio"),
		KeycloakJWKSURL:       str("KEYCLOAK_JWKS_URL", "http://localhost:8180/realms/folio/protocol/openid-connect/certs"),
		KeycloakAudience:      str("KEYCLOAK_AUDIENCE", "folio-api"),
		StorageProvider:       str("STORAGE_PROVIDER", "s3"),
		S3Endpoint:            str("S3_ENDPOINT", "http://localhost:9000"),
		S3PublicEndpoint:      str("S3_PUBLIC_ENDPOINT", "http://localhost:9000"),
		S3Region:              str("S3_REGION", "us-east-1"),
		S3Bucket:              str("S3_BUCKET", "folio-receipts"),
		S3UsePathStyle:        pathStyle,
		SignedURLTTL:          ttl,
		OCRServiceURL:         str("OCR_SERVICE_URL", "http://localhost:8090"),
		CORSAllowedOrigins:    list("CORS_ALLOWED_ORIGINS", []string{"http://localhost:5173"}),
	}, nil
}

func str(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func intEnv(key string, def int) (int, error) {
	v := str(key, "")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("config: %s must be an integer: %w", key, err)
	}
	return n, nil
}

func boolEnv(key string, def bool) (bool, error) {
	v := str(key, "")
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("config: %s must be a boolean: %w", key, err)
	}
	return b, nil
}

func durationEnv(key string, def time.Duration) (time.Duration, error) {
	v := str(key, "")
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("config: %s must be a duration (e.g. 5m): %w", key, err)
	}
	return d, nil
}

func list(key string, def []string) []string {
	v := str(key, "")
	if v == "" {
		return def
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
