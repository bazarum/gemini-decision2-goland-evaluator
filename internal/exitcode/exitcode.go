// Package exitcode centralizes exit codes, with the same table as ralph.
package exitcode

type Code int

const (
	Success      Code = 0
	Controlled   Code = 1 // the run finished but some item failed on every model
	Usage        Code = 2
	Config       Code = 4
	Environment  Code = 5
	Inconsistent Code = 7
	Internal     Code = 8
)
