package main

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
)

//go:embed model/studio.glb
var studioGLB []byte

type point [3]float64

func (p point) add(q point) point   { return point{p[0] + q[0], p[1] + q[1], p[2] + q[2]} }
func (p point) mul(s float64) point { return point{p[0] * s, p[1] * s, p[2] * s} }
func (p point) sub(q point) point   { return p.add(q.mul(-1)) }
func (p point) dot(q point) float64 { return p[0]*q[0] + p[1]*q[1] + p[2]*q[2] }
func (p point) cross(q point) point {
	return point{p[1]*q[2] - p[2]*q[1], p[2]*q[0] - p[0]*q[2], p[0]*q[1] - p[1]*q[0]}
}
func (p point) unit() point { return p.mul(1 / math.Sqrt(p.dot(p))) }

func fromVector(v vector) point { return point{float64(v[0]), float64(v[1]), float64(v[2])} }

type mesh struct {
	points  []point
	indices []int
}

func loadMeshes(data []byte) (mesh, mesh, error) {
	if len(data) < 28 || string(data[:4]) != "glTF" {
		return mesh{}, mesh{}, errors.New("invalid Blender GLB")
	}
	headerEnd := 20 + int(binary.LittleEndian.Uint32(data[12:]))
	if headerEnd+8 > len(data) {
		return mesh{}, mesh{}, errors.New("truncated Blender GLB")
	}
	var document struct {
		Nodes []struct {
			Name string
			Mesh *int
		}
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int
				Indices    int
			}
		}
		Accessors []struct {
			BufferView, ByteOffset, ComponentType, Count int
		}
		BufferViews []struct{ ByteOffset, ByteStride int }
	}
	if err := json.Unmarshal(data[20:headerEnd], &document); err != nil {
		return mesh{}, mesh{}, err
	}
	bin := data[headerEnd+8:]
	access := func(index, width int) (int, int, int, error) {
		if index < 0 || index >= len(document.Accessors) {
			return 0, 0, 0, errors.New("invalid mesh accessor")
		}
		a := document.Accessors[index]
		if a.BufferView < 0 || a.BufferView >= len(document.BufferViews) || a.Count < 1 {
			return 0, 0, 0, errors.New("invalid mesh buffer view")
		}
		view := document.BufferViews[a.BufferView]
		start, stride := view.ByteOffset+a.ByteOffset, view.ByteStride
		if stride == 0 {
			stride = width
		}
		if start < 0 || stride < width || start+(a.Count-1)*stride+width > len(bin) {
			return 0, 0, 0, errors.New("invalid mesh buffer range")
		}
		return start, stride, a.Count, nil
	}
	find := func(name string) (mesh, error) {
		for _, node := range document.Nodes {
			if node.Name != name || node.Mesh == nil {
				continue
			}
			if *node.Mesh < 0 || *node.Mesh >= len(document.Meshes) || len(document.Meshes[*node.Mesh].Primitives) != 1 {
				break
			}
			part := document.Meshes[*node.Mesh].Primitives[0]
			start, stride, count, err := access(part.Attributes["POSITION"], 12)
			if err != nil {
				return mesh{}, err
			}
			result := mesh{points: make([]point, count)}
			for i := range result.points {
				for axis := range 3 {
					result.points[i][axis] = float64(math.Float32frombits(binary.LittleEndian.Uint32(bin[start+i*stride+axis*4:])))
				}
			}
			if part.Indices < 0 || part.Indices >= len(document.Accessors) {
				return mesh{}, errors.New("invalid index accessor")
			}
			width := 2
			if document.Accessors[part.Indices].ComponentType == 5125 {
				width = 4
			}
			start, stride, count, err = access(part.Indices, width)
			if err != nil {
				return mesh{}, err
			}
			if count%3 != 0 {
				return mesh{}, errors.New("expected mesh triangles")
			}
			result.indices = make([]int, count)
			for i := range result.indices {
				element := bin[start+i*stride:]
				index := int(binary.LittleEndian.Uint16(element))
				if width == 4 {
					index = int(binary.LittleEndian.Uint32(element))
				}
				if index < 0 || index >= len(result.points) {
					return mesh{}, errors.New("mesh index out of range")
				}
				result.indices[i] = index
			}
			return result, nil
		}
		return mesh{}, errors.New("missing Blender mesh: " + name)
	}
	body, err := find("Body")
	if err != nil {
		return mesh{}, mesh{}, err
	}
	sticker, err := find("Sticker")
	return body, sticker, err
}
