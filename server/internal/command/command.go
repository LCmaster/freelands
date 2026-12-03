package command

type Command interface {
	CommandName() string
}

type QueuedCommand struct {
	Command Command
	Reply   chan error
}
