package parquetexporter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/exporter/exportertest"
)

func TestFactory_Type(t *testing.T) {
	factory := NewFactory()
	assert.Equal(t, component.MustNewType("parquet"), factory.Type())
}

func TestFactory_CreateDefaultConfig(t *testing.T) {
	factory := NewFactory()
	cfg := factory.CreateDefaultConfig()
	require.NotNil(t, cfg)

	pCfg, ok := cfg.(*Config)
	require.True(t, ok)

	assert.Equal(t, int64(32*1024*1024), pCfg.MaxSegmentSizeBytes)
	assert.Equal(t, 15*time.Second, pCfg.MaxSegmentDuration)
	assert.Equal(t, 50000, pCfg.MaxSegmentSpans)
	assert.Equal(t, "snappy", pCfg.Compression)
	assert.False(t, pCfg.Storage.Enabled)
}

func TestFactory_CreateTraces(t *testing.T) {
	factory := NewFactory()
	cfg := factory.CreateDefaultConfig()
	pCfg := cfg.(*Config)
	pCfg.SpoolDirectory = t.TempDir()
	pCfg.OutputDirectory = t.TempDir()

	exp, err := factory.CreateTraces(
		context.Background(),
		exportertest.NewNopSettings(factory.Type()),
		cfg,
	)
	require.NoError(t, err)
	require.NotNil(t, exp)

	assert.NoError(t, exp.Start(context.Background(), nil))
	assert.NoError(t, exp.Shutdown(context.Background()))
}

func TestFactory_CreateMetrics(t *testing.T) {
	factory := NewFactory()
	cfg := factory.CreateDefaultConfig()
	pCfg := cfg.(*Config)
	pCfg.SpoolDirectory = t.TempDir()
	pCfg.OutputDirectory = t.TempDir()

	exp, err := factory.CreateMetrics(
		context.Background(),
		exportertest.NewNopSettings(factory.Type()),
		cfg,
	)
	require.NoError(t, err)
	require.NotNil(t, exp)

	assert.NoError(t, exp.Start(context.Background(), nil))
	assert.NoError(t, exp.Shutdown(context.Background()))
}

func TestFactory_CreateLogs(t *testing.T) {
	factory := NewFactory()
	cfg := factory.CreateDefaultConfig()
	pCfg := cfg.(*Config)
	pCfg.SpoolDirectory = t.TempDir()
	pCfg.OutputDirectory = t.TempDir()

	exp, err := factory.CreateLogs(
		context.Background(),
		exportertest.NewNopSettings(factory.Type()),
		cfg,
	)
	require.NoError(t, err)
	require.NotNil(t, exp)

	assert.NoError(t, exp.Start(context.Background(), nil))
	assert.NoError(t, exp.Shutdown(context.Background()))
}

func TestFactory_CreateTraces_InvalidConfig(t *testing.T) {
	factory := NewFactory()
	_, err := factory.CreateTraces(
		context.Background(),
		exportertest.NewNopSettings(factory.Type()),
		nil,
	)
	require.Error(t, err)
}

func TestFactory_CreateMetrics_InvalidConfig(t *testing.T) {
	factory := NewFactory()
	_, err := factory.CreateMetrics(
		context.Background(),
		exportertest.NewNopSettings(factory.Type()),
		nil,
	)
	require.Error(t, err)
}

func TestFactory_CreateLogs_InvalidConfig(t *testing.T) {
	factory := NewFactory()
	_, err := factory.CreateLogs(
		context.Background(),
		exportertest.NewNopSettings(factory.Type()),
		nil,
	)
	require.Error(t, err)
}
