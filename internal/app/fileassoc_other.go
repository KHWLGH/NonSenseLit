//go:build !windows

package app

type noopFileAssocBackend struct{}

func newPlatformFileAssocBackend() fileAssocBackend { return noopFileAssocBackend{} }

func (noopFileAssocBackend) Supported() bool        { return false }
func (noopFileAssocBackend) IsRegistered() bool     { return false }
func (noopFileAssocBackend) Refresh()               {}
func (noopFileAssocBackend) Register() error        { return nil }
func (noopFileAssocBackend) Unregister() error      { return nil }
func (noopFileAssocBackend) OpenDefaultApps() error { return nil }
