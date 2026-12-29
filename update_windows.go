package main

import (
	"devstack/internal/stack"
	"devstack/internal/update"
	"errors"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) startServices() {
	if !a.started.CompareAndSwap(false, true) {
		return
	}
	go func() {
		if !a.quitting.Load() {
			if msg := stack.Call(a.home, "startup").Error; msg != "" {
				_, _ = wr.MessageDialog(a.ctx, wr.MessageDialogOptions{Type: wr.ErrorDialog, Title: "DevStack", Message: msg})
			}
		}
	}()
}

func (a *App) UpdateReady() (string, error) {
	msg, err := update.Acknowledge(a.home)
	if err == nil {
		a.startServices()
	}
	return msg, err
}

func (a *App) UpdateVersion() string { return update.Current }

func (a *App) CheckUpdate(channel string) (update.Info, error) {
	return update.Check(a.home, channel)
}

func (a *App) InstallUpdate(channel, tag, digest string) error {
	if !a.updating.CompareAndSwap(false, true) {
		return errors.New("Đang cập nhật")
	}
	defer a.updating.Store(false)
	dir, err := update.Prepare(a.home, channel, tag, digest)
	if err != nil {
		return err
	}
	if !a.quitting.CompareAndSwap(false, true) {
		return errors.New("DevStack đang thoát")
	}
	if msg := stack.Call(a.home, "shutdown").Error; msg != "" {
		a.quitting.Store(false)
		return errors.New(msg)
	}
	if err = update.StartWorker(dir, tag, digest); err != nil {
		a.quitting.Store(false)
		return err
	}
	wr.Quit(a.ctx)
	return nil
}
