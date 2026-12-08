package storage

import (
	"context"
	"testing"
	"time"
)

func TestSaveAndGetMetricSamples(t *testing.T) {
	db, err := NewSQLiteDB(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Truncate(time.Microsecond)

	samples := []MetricSample{
		{
			CollectedAt:   now,
			ResourceType:  "POD",
			ResourceName:  "platformpilot-pod-1",
			Namespace:     "platformpilot",
			CPUMillicores: 25,
			MemoryBytes:   20 * 1024 * 1024,
		},
		{
			CollectedAt:   now.Add(time.Second),
			ResourceType:  "POD",
			ResourceName:  "platformpilot-pod-2",
			Namespace:     "platformpilot",
			CPUMillicores: 40,
			MemoryBytes:   30 * 1024 * 1024,
		},
	}

	err = SaveMetricSamples(context.Background(), db, samples)
	if err != nil {
		t.Fatalf("save metrics: %v", err)
	}

	results, err := GetMetricSamples(
		context.Background(),
		db,
		"platformpilot",
		"POD",
		"",
		time.Time{},
		100,
	)
	if err != nil {
		t.Fatalf("get metrics: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 samples, got %d", len(results))
	}

	// Results are ordered newest first.
	if results[0].ResourceName != "platformpilot-pod-2" {
		t.Errorf("unexpected first result: %s", results[0].ResourceName)
	}

	if results[0].CPUMillicores != 40 {
		t.Errorf("expected 40 millicores, got %d", results[0].CPUMillicores)
	}

	if results[0].MemoryBytes != 30*1024*1024 {
		t.Errorf("unexpected memory value: %d", results[0].MemoryBytes)
	}
}

func TestSaveMetricSamplesRollback(t *testing.T) {
	db, err := NewSQLiteDB(t.TempDir() + "/rollback.db")
	if err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	defer db.Close()

	samples := []MetricSample{
		{
			CollectedAt:   time.Now().UTC(),
			ResourceType:  "POD",
			ResourceName:  "valid-pod",
			Namespace:     "platformpilot",
			CPUMillicores: 10,
			MemoryBytes:   1024,
		},
		{
			CollectedAt:   time.Now().UTC(),
			ResourceType:  "INVALID",
			ResourceName:  "invalid-resource",
			CPUMillicores: 10,
			MemoryBytes:   1024,
		},
	}

	err = SaveMetricSamples(context.Background(), db, samples)
	if err == nil {
		t.Fatal("expected an error for invalid resource type")
	}

	results, err := GetMetricSamples(
		context.Background(),
		db,
		"",
		"",
		"",
		time.Time{},
		100,
	)
	if err != nil {
		t.Fatalf("query metrics: %v", err)
	}

	if len(results) != 0 {
		t.Fatalf("expected transaction rollback, found %d records", len(results))
	}
}

func TestSaveEmptyMetricSamples(t *testing.T) {
	db, err := NewSQLiteDB(t.TempDir() + "/empty.db")
	if err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	defer db.Close()

	err = SaveMetricSamples(context.Background(), db, nil)
	if err != nil {
		t.Fatalf("empty sample batch should not fail: %v", err)
	}
}
