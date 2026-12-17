package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Метрики длительности выполнения запроса и счетчик успешно использованных фильтров.

var (
	imageProcessingDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name: "image_processing_duration_seconds",
		Help: "Time spent processing an image in seconds",
	})

	imageFiltersApplied = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "image_filters_applied_total",
		Help: "Number of successfully applied image filters",
	}, []string{"filter"})
)