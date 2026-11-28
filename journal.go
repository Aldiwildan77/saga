package saga

// Record is the journal entry of one node run. Rollback walks the records to
// compensate the steps that succeeded.
type Record struct {
	Node      nodeRunner
	Input     any
	Children  []*Record
	Result    any
	Succeeded bool
}

// HasNode reports whether r holds a node.
func (r *Record) HasNode() bool {
	return r != nil && r.Node != nil
}
