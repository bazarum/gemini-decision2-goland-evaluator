package decision

import (
	"context"
	"sync"
)

// Fake es un proveedor en memoria para tests: devuelve en orden los errores
// de Errs y, cuando se agotan, Resp.
type Fake struct {
	mu    sync.Mutex
	Errs  []error
	Resp  Response
	Calls int
}

func (f *Fake) Decide(ctx context.Context, model string, req Request) (Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls++
	if len(f.Errs) > 0 {
		err := f.Errs[0]
		f.Errs = f.Errs[1:]
		return Response{}, err
	}
	r := f.Resp
	r.ProviderModel = model
	return r, nil
}
