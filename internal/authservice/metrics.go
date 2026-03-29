package authservice

import "github.com/prometheus/client_golang/prometheus"

type Metrics interface {
	ObserveRegistration(result string)
	ObserveLogin(result string)
	ObserveCurrentUser(result string)
}

type noopMetrics struct{}

func (noopMetrics) ObserveRegistration(string) {}
func (noopMetrics) ObserveLogin(string)        {}
func (noopMetrics) ObserveCurrentUser(string)  {}

type promMetrics struct {
	registrations *prometheus.CounterVec
	logins        *prometheus.CounterVec
	currentUser   *prometheus.CounterVec
}

func NewPromMetrics(reg prometheus.Registerer) Metrics {
	m := &promMetrics{
		registrations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "auth_service",
			Name:      "business_registrations_total",
			Help:      "Total user registration attempts by result.",
		}, []string{"result"}),
		logins: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "auth_service",
			Name:      "business_logins_total",
			Help:      "Total login attempts by result.",
		}, []string{"result"}),
		currentUser: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "expense_tracker",
			Subsystem: "auth_service",
			Name:      "business_current_user_requests_total",
			Help:      "Total current-user endpoint calls by result.",
		}, []string{"result"}),
	}

	reg.MustRegister(m.registrations, m.logins, m.currentUser)
	return m
}

func (m *promMetrics) ObserveRegistration(result string) {
	m.registrations.WithLabelValues(result).Inc()
}

func (m *promMetrics) ObserveLogin(result string) {
	m.logins.WithLabelValues(result).Inc()
}

func (m *promMetrics) ObserveCurrentUser(result string) {
	m.currentUser.WithLabelValues(result).Inc()
}
