package combatdb

import (
	"wizoracle/internal/gamedata"
)

func strProp(pm map[string]*gamedata.BindProperty, name string) string {
	if p := pm[name]; p != nil {
		if s, ok := p.Value.(string); ok {
			return s
		}
	}
	return ""
}

func boolProp(pm map[string]*gamedata.BindProperty, name string) bool {
	if p := pm[name]; p != nil {
		if v, ok := p.Value.(bool); ok {
			return v
		}
	}
	return false
}

func intProp(pm map[string]*gamedata.BindProperty, name string) int32 {
	if p := pm[name]; p != nil {
		switch v := p.Value.(type) {
		case int32:
			return v
		case int:
			return int32(v)
		case uint32:
			return int32(v)
		case uint8:
			return int32(v)
		}
	}
	return 0
}

func uintProp(pm map[string]*gamedata.BindProperty, name string) uint32 {
	if p := pm[name]; p != nil {
		switch v := p.Value.(type) {
		case uint32:
			return v
		case int32:
			return uint32(v)
		case int:
			return uint32(v)
		}
	}
	return 0
}

func uint64Prop(pm map[string]*gamedata.BindProperty, name string) uint64 {
	if p := pm[name]; p != nil {
		switch v := p.Value.(type) {
		case uint64:
			return v
		case uint32:
			return uint64(v)
		case int64:
			return uint64(v)
		}
	}
	return 0
}

func floatProp(pm map[string]*gamedata.BindProperty, name string) float32 {
	if p := pm[name]; p != nil {
		if v, ok := p.Value.(float32); ok {
			return v
		}
	}
	return 0
}

func stringListProp(pm map[string]*gamedata.BindProperty, name string) []string {
	p := pm[name]
	if p == nil {
		return nil
	}
	items, ok := p.Value.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func uintListProp(pm map[string]*gamedata.BindProperty, name string) []uint32 {
	p := pm[name]
	if p == nil {
		return nil
	}
	items, ok := p.Value.([]interface{})
	if !ok {
		return nil
	}
	out := make([]uint32, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case uint32:
			out = append(out, v)
		case int32:
			out = append(out, uint32(v))
		}
	}
	return out
}

func appendFlag(flags []string, name string, value bool) []string {
	if value {
		return append(flags, name)
	}
	return flags
}

func unknownFields(obj *gamedata.BindObject, scope string) []UnknownField {
	if obj == nil {
		return nil
	}
	var out []UnknownField
	for _, p := range obj.Properties {
		if p == nil || (p.Name != "" && p.Opaque == nil && p.Error == "") {
			continue
		}
		u := UnknownField{
			Hash:      hex32(p.Hash),
			Scope:     scope,
			Name:      p.Name,
			Type:      p.Type,
			FrameBits: p.SizeBits,
			Error:     p.Error,
		}
		if p.Opaque != nil {
			u.PayloadBits = p.Opaque.BitLength
			u.HexPrefix = p.Opaque.HexPrefix
			if len(p.Opaque.Strings) != 0 {
				u.Strings = append([]string(nil), p.Opaque.Strings...)
			}
		}
		out = append(out, u)
	}
	return out
}

func inferredFields(obj *gamedata.BindObject) map[string]any {
	if obj == nil {
		return nil
	}
	var out map[string]any
	for _, p := range obj.Properties {
		key, value, ok := inferOpaqueField(p)
		if !ok {
			continue
		}
		if out == nil {
			out = map[string]any{}
		}
		out[key] = value
	}
	return out
}

func sourceRef(e gamedata.Entry, encoding string, obj *gamedata.BindObject) SourceRef {
	ref := SourceRef{
		Path:     e.Name,
		Index:    e.Index,
		Size:     e.Size,
		CRC32:    hexCRC(e.CRC32),
		Encoding: encoding,
	}
	if obj != nil {
		name, inferred := objectClassName(obj)
		ref.ObjectClass = name
		ref.ObjectClassHash = hex32(obj.TypeHash)
		ref.ObjectClassInferred = inferred
	}
	return ref
}

func countUnknownAndErrors(fields []UnknownField) (unknown, decodeErrors int) {
	for _, f := range fields {
		unknown++
		if f.Error != "" {
			decodeErrors++
		}
	}
	return
}
