package dispatcher

type Dispatcher struct {
}

func New() *Dispatcher {
	return &Dispatcher{}
}

type FailureReporter struct {
	failures chan error
}

func (r *FailureReporter) Report(err error) {
	r.failures <- err
}

func (r *FailureReporter) Check() <-chan error {
	return r.failures
}

func NewReporter() *FailureReporter {
	return &FailureReporter{failures: make(chan error)}
}
