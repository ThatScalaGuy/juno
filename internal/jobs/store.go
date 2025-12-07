package jobs

// Store defines the interface for job persistence.
type Store interface {
	Create(job *Job) error
	Update(job *Job) error
	Get(id string) (*Job, bool)
	List() []*Job
	Delete(id string)
}
