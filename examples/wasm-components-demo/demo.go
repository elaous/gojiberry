//go:build js && wasm

package main

import "github.com/elaous/xango"

func demo(name string, children ...xango.Node) xango.Node {
	kids := append([]xango.Node{xango.El("h3", nil, xango.Text(name))}, children...)
	return xango.El("section", []xango.Attr{xango.A("id", "demo-"+name)}, kids...)
}

func group(title string) xango.Node { return xango.El("h2", nil, xango.Text(title)) }

func result(id, value string) xango.Node {
	return xango.El("span", []xango.Attr{xango.A("id", id)}, xango.Text(value))
}

func text(s string) xango.Node { return xango.El("p", nil, xango.Text(s)) }

func toggle[T comparable](list []T, v T, on bool) []T {
	out := make([]T, 0, len(list)+1)
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	if on {
		out = append(out, v)
	}
	return out
}
