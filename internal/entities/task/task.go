package task

type Task struct {
	Name string
	Cmd  Cmd
	Env  map[string]string
}

type Cmd struct {
	Command string
	Args    []string
}
