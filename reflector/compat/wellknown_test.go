package compat

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

func TestWellKnownUUID(t *testing.T) {
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[UUIDField]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	def, ok := out["UUID"]
	if !ok {
		t.Fatalf("no UUID component in %v", out)
	}
	if b, err := json.Marshal(def); err != nil || string(b) != `{"type":"string","format":"uuid","examples":["248df4b7-aa70-47b8-a036-33ac447e668d"]}` {
		t.Errorf("UUID = %s, %v", b, err)
	}
	holder, ok := out["UUIDField"]
	if !ok {
		t.Fatalf("no UUIDField component in %v", out)
	}
	if len(holder.Props) != 1 || holder.Props[0].Name != "id" {
		t.Fatalf("UUIDField properties %v, want id only", holder.Props)
	}
	if b, err := json.Marshal(holder.Props[0].Schema); err != nil || string(b) != `{"$ref":"#/components/schemas/UUID"}` {
		t.Errorf("UUIDField.id = %s, %v", b, err)
	}
}
