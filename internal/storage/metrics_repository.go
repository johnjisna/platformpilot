package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type MetricSample struct {
	CollectedAt   time.Time `json:"collectedAt"`
	ResourceType  string    `json:"resourceType"`
	ResourceName  string    `json:"resourceName"`
	Namespace     string    `json:"namespace,omitempty"`
	CPUMillicores int64     `json:"cpuMillicores"`
	MemoryBytes   int64     `json:"memoryBytes"`
}

// SaveMetricSamples stores multiple metric samples atomically.
func SaveMetricSamples(
	ctx context.Context,
	db *sql.DB,
	samples []MetricSample,
) error {
	if db == nil {
		return fmt.Errorf("database cannot be nil")
	}

	if len(samples) == 0 {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin metrics transaction: %w", err)
	}
	defer tx.Rollback()

	query := `
		INSERT INTO metrics_samples (
			collected_at,
			resource_type,
			resource_name,
			namespace,
			cpu_millicores,
			memory_bytes
		)
		VALUES (?, ?, ?, ?, ?, ?)
	`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare metrics insert: %w", err)
	}
	defer stmt.Close()

	for _, sample := range samples {
		sample.ResourceType = strings.ToUpper(
			strings.TrimSpace(sample.ResourceType),
		)
		sample.ResourceName = strings.TrimSpace(sample.ResourceName)
		sample.Namespace = strings.TrimSpace(sample.Namespace)

		if sample.ResourceType != "POD" && sample.ResourceType != "NODE" {
			return fmt.Errorf(
				"invalid resource type %q: expected POD or NODE",
				sample.ResourceType,
			)
		}

		if sample.ResourceName == "" {
			return fmt.Errorf("resource name cannot be empty")
		}

		if sample.CollectedAt.IsZero() {
			return fmt.Errorf("collection timestamp cannot be zero")
		}

		if sample.CPUMillicores < 0 || sample.MemoryBytes < 0 {
			return fmt.Errorf("CPU and memory values cannot be negative")
		}

		if sample.ResourceType == "POD" && sample.Namespace == "" {
			return fmt.Errorf("pod namespace cannot be empty")
		}

		_, err := stmt.ExecContext(
			ctx,
			sample.CollectedAt.UTC().Format(time.RFC3339Nano),
			sample.ResourceType,
			sample.ResourceName,
			sample.Namespace,
			sample.CPUMillicores,
			sample.MemoryBytes,
		)

		if err != nil {
			return fmt.Errorf(
				"insert metrics for %s: %w",
				sample.ResourceName,
				err,
			)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit metrics transaction: %w", err)
	}

	return nil
}

// GetMetricSamples retrieves historical metrics using optional filters.
// A zero since timestamp means no lower time boundary.
func GetMetricSamples(
	ctx context.Context,
	db *sql.DB,
	namespace string,
	resourceType string,
	resourceName string,
	since time.Time,
	limit int,
) ([]MetricSample, error) {
	if db == nil {
		return nil, fmt.Errorf("database cannot be nil")
	}

	if limit <= 0 {
		limit = 500
	}

	if limit > 10000 {
		return nil, fmt.Errorf("limit cannot exceed 10000")
	}

	namespace = strings.TrimSpace(namespace)
	resourceType = strings.ToUpper(strings.TrimSpace(resourceType))
	resourceName = strings.TrimSpace(resourceName)

	if resourceType != "" &&
		resourceType != "POD" &&
		resourceType != "NODE" {
		return nil, fmt.Errorf("invalid resource type: %s", resourceType)
	}

	sinceValue := ""
	if !since.IsZero() {
		sinceValue = since.UTC().Format(time.RFC3339Nano)
	}

	query := `
		SELECT
			collected_at,
			resource_type,
			resource_name,
			namespace,
			cpu_millicores,
			memory_bytes
		FROM metrics_samples
		WHERE (? = '' OR namespace = ?)
		  AND (? = '' OR resource_type = ?)
		  AND (? = '' OR resource_name = ?)
		  AND (? = '' OR collected_at >= ?)
		ORDER BY collected_at DESC
		LIMIT ?
	`

	rows, err := db.QueryContext(
		ctx,
		query,
		namespace, namespace,
		resourceType, resourceType,
		resourceName, resourceName,
		sinceValue, sinceValue,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query historical metrics: %w", err)
	}
	defer rows.Close()

	samples := make([]MetricSample, 0)

	for rows.Next() {
		var sample MetricSample
		var collectedAt string
		var dbNamespace sql.NullString

		err := rows.Scan(
			&collectedAt,
			&sample.ResourceType,
			&sample.ResourceName,
			&dbNamespace,
			&sample.CPUMillicores,
			&sample.MemoryBytes,
		)
		if err != nil {
			return nil, fmt.Errorf("scan metrics sample: %w", err)
		}

		sample.CollectedAt, err = time.Parse(
			time.RFC3339Nano,
			collectedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("parse collection timestamp: %w", err)
		}

		if dbNamespace.Valid {
			sample.Namespace = dbNamespace.String
		}

		samples = append(samples, sample)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate metrics samples: %w", err)
	}

	return samples, nil
}
