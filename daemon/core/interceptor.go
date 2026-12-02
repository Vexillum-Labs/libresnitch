package core

type Interceptor interface {
	Start() error
	Stop()
	Connections() <-chan *Connection
}
