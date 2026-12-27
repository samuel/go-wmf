package play

// unsupportedObject fills the slot of an object that cannot be used.
type unsupportedObject struct{}

// objectTable holds the objects created by a file. A free slot is nil.
type objectTable struct {
	slots []any
	free  int // no slot before this one is free
}

// add stores an object in the lowest free slot.
func (t *objectTable) add(obj any) {
	for t.free < len(t.slots) && t.slots[t.free] != nil {
		t.free++
	}
	if t.free == len(t.slots) {
		t.slots = append(t.slots, obj)
	} else {
		t.slots[t.free] = obj
	}
	t.free++
}

func (t *objectTable) get(i uint16) any {
	if int(i) >= len(t.slots) {
		return nil
	}
	return t.slots[i]
}

func (t *objectTable) remove(i uint16) {
	if int(i) < len(t.slots) {
		t.slots[i] = nil
		t.free = min(t.free, int(i))
	}
}
