package main

import (
	"reflect"
	"testing"
)

func TestDesktopBridge(t *testing.T) {
	typ := reflect.TypeOf(&App{})
	for _, name := range []string{"ExecuteCommand", "SetConfig", "SaveImage", "LoadRemoteImage"} {
		if _, ok := typ.MethodByName(name); ok {
			t.Errorf("unrestricted bridge method %s", name)
		}
	}
	for _, name := range []string{"GetLocalImages", "StartTransfer", "StopTransfer", "ProbeHostKey", "GetHosts", "GetLogs"} {
		if _, ok := typ.MethodByName(name); !ok {
			t.Errorf("missing %s", name)
		}
	}
}
