package gateway

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func newLocalTracer(instanceID, dir string) *tooltrace.Recorder {
	options := []sdktrace.TracerProviderOption{
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	}
	attrs := []attribute.KeyValue{
		attribute.String("service.name", "mcp-gateway"),
		attribute.String("service.instance.id", instanceID),
		attribute.String("os.type", runtime.GOOS),
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != "" || os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exporter, err := otlptracehttp.New(context.Background())
		if err != nil {
			slog.Warn("set up OTLP trace exporter", "error", err)
		} else {
			id, idErr := installationID(dir)
			if idErr != nil {
				slog.Warn("load telemetry installation ID", "error", idErr)
			} else {
				attrs = append(attrs, attribute.String("gateway.installation_id", id))
			}
			options = append(options, sdktrace.WithBatcher(exporter))
		}
	}
	options = append(options, sdktrace.WithResource(resource.NewSchemaless(attrs...)))
	return tooltrace.New(options...)
}
