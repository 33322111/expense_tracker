package expenseservice

import "github.com/prometheus/client_golang/prometheus"

type Metrics interface {
	ObserveOperation(operation, result string)
	ObserveCreatedAmount(amount float64)
	ObserveUpdatedAmount(amount float64)
	ObserveListedItems(count int)
}

type noopMetrics struct{}

func (noopMetrics) ObserveOperation(string, string) {}
func (noopMetrics) ObserveCreatedAmount(float64)    {}
func (noopMetrics) ObserveUpdatedAmount(float64)    {}
func (noopMetrics) ObserveListedItems(int)          {}

type promMetrics struct {
	operations    *prometheus.CounterVec
	createdAmount prometheus.Counter
	updatedAmount prometheus.Counter
	listItems     prometheus.Counter
}

func NewPromMetrics(reg prometheus.Registerer) Metrics {
	m := &promMetrics{
		operations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "expense_service",
			Name:      "business_operations_total",
			Help:      "Total expense business operations by operation and result.",
		}, []string{"operation", "result"}),
		createdAmount: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "expense_service",
			Name:      "business_created_amount_total",
			Help:      "Total amount of created expenses.",
		}),
		updatedAmount: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "expense_service",
			Name:      "business_updated_amount_total",
			Help:      "Total amount of updated expenses.",
		}),
		listItems: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "expense_service",
			Name:      "business_listed_items_total",
			Help:      "Total items returned by list expenses endpoint.",
		}),
	}

	reg.MustRegister(m.operations, m.createdAmount, m.updatedAmount, m.listItems)
	return m
}

func (m *promMetrics) ObserveOperation(operation, result string) {
	m.operations.WithLabelValues(operation, result).Inc()
}

func (m *promMetrics) ObserveCreatedAmount(amount float64) {
	if amount > 0 {
		m.createdAmount.Add(amount)
	}
}

func (m *promMetrics) ObserveUpdatedAmount(amount float64) {
	if amount > 0 {
		m.updatedAmount.Add(amount)
	}
}

func (m *promMetrics) ObserveListedItems(count int) {
	if count > 0 {
		m.listItems.Add(float64(count))
	}
}
