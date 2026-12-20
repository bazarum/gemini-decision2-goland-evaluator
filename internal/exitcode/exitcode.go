// Package exitcode centraliza los códigos de salida, con la misma tabla que ralph.
package exitcode

type Code int

const (
	Success      Code = 0
	Controlled   Code = 1 // la evaluación terminó pero algún ítem falló en todos los modelos
	Usage        Code = 2
	Config       Code = 4
	Environment  Code = 5
	Inconsistent Code = 7
	Internal     Code = 8
)
