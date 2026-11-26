package task

type Task struct {
	Name string
	Cmd  string
	Env  map[string]string
}
