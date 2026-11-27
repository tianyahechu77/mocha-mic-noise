// mixctl v2 - minimal ALSA control tool for Android/ARM (replaces broken tinymix_mocha set)
// usage: mixctl [-c card] list [pattern] | info NAME | get NAME | set NAME VALUE...
//
// Layout notes (empirical on Xiaomi mocha / kernel 3.10 vendor asound.h):
//   elem_id  = 64 bytes (ELEM_INFO works with it)
//   elem_info = 272 bytes, union at 80 (items/item/name[64])
//   elem_value total = 712 bytes, values/items at struct offset 72
//
// ALSA enum info returns ONE item name per call, selected by value.enumerated.item.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type elemID struct {
	Numid     uint32
	Iface     uint32
	Device    uint32
	Subdevice uint32
	Name      [44]byte
	Index     uint32
}

type elemList struct {
	Offset   uint32
	Space    uint32
	Used     uint32
	Count    uint32
	Pids     uintptr
	Reserved [50]byte
}

type elemInfo struct {
	ID       elemID
	Type     uint32
	Access   uint32
	Count    uint32
	_        uint32
	Value    [128]byte
	Reserved [64]byte
}

// oversized buffer; kernel only maps the first 712 bytes
type elemValue struct {
	ID       elemID
	Value    [1024]byte
	Reserved [128]byte
}

const (
	ifaceMixer  = 2
	tBool       = 1
	tInt        = 2
	tEnum       = 3
	tBytes      = 4
	tIec958     = 5
	tInt64      = 6
	elemValSize = 712
	elemValOff  = 72 // offset of the value union inside struct snd_ctl_elem_value
)

func req(nr uint32, size uintptr) uintptr {
	return uintptr(uint32(3)<<30 | uint32(size)<<16 | uint32('U')<<8 | nr)
}

func ioctl(fd uintptr, r uintptr, arg unsafe.Pointer) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, r, uintptr(arg))
	if e != 0 {
		return e
	}
	return nil
}

func listCtls(fd uintptr) ([]elemID, error) {
	var l elemList
	if err := ioctl(fd, req(0x10, unsafe.Sizeof(l)), unsafe.Pointer(&l)); err != nil {
		return nil, err
	}
	n := l.Count
	if n == 0 {
		return nil, fmt.Errorf("no controls")
	}
	ids := make([]elemID, n)
	l = elemList{Space: n, Pids: uintptr(unsafe.Pointer(&ids[0]))}
	if err := ioctl(fd, req(0x10, unsafe.Sizeof(l)), unsafe.Pointer(&l)); err != nil {
		return nil, err
	}
	return ids[:l.Used], nil
}

func getInfo(fd uintptr, id elemID) (elemInfo, error) {
	var in elemInfo
	in.ID = id
	err := ioctl(fd, req(0x11, unsafe.Sizeof(in)), unsafe.Pointer(&in))
	return in, err
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func getName(e elemID) string { return cstr(e.Name[:]) }

func findByName(ids []elemID, name string) (elemID, error) {
	for _, id := range ids {
		if getName(id) == name && id.Iface == ifaceMixer {
			return id, nil
		}
	}
	return elemID{}, fmt.Errorf("control %q not found", name)
}

func typeName(t uint32) string {
	switch t {
	case tBool:
		return "BOOL"
	case tInt:
		return "INT"
	case tEnum:
		return "ENUM"
	case tBytes:
		return "BYTES"
	case tIec958:
		return "IEC958"
	case tInt64:
		return "INT64"
	}
	return "?"
}

// value-union region as raw bytes
func valBytes(v *elemValue) []byte {
	p := (*[1216]byte)(unsafe.Pointer(v))
	return p[elemValOff:elemValSize]
}

func enumCount(fd uintptr, id elemID) int {
	in, err := getInfo(fd, id)
	if err != nil {
		return 0
	}
	return int(binary.LittleEndian.Uint32(in.Value[0:4]))
}

func enumName(fd uintptr, id elemID, i uint32) string {
	var q elemInfo
	q.ID = id
	binary.LittleEndian.PutUint32(q.Value[4:8], i)
	if ioctl(fd, req(0x11, unsafe.Sizeof(q)), unsafe.Pointer(&q)) != nil {
		return "?"
	}
	return cstr(q.Value[8:72])
}

func enumNames(fd uintptr, id elemID) []string {
	n := enumCount(fd, id)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, enumName(fd, id, uint32(i)))
	}
	return out
}

func readCtl(fd uintptr, id elemID) (*elemValue, error) {
	var v elemValue
	v.ID = id
	err := ioctl(fd, req(0x12, elemValSize), unsafe.Pointer(&v))
	return &v, err
}

func main() {
	card := 1
	args := os.Args[1:]
	for len(args) >= 2 && args[0] == "-c" {
		card, _ = strconv.Atoi(args[1])
		args = args[2:]
	}
	if len(args) < 1 {
		fmt.Println("usage: mixctl [-c card] list [pattern] | info NAME | get NAME | set NAME VALUE...")
		os.Exit(2)
	}
	path := fmt.Sprintf("/dev/snd/controlC%d", card)
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open %s: %v\n", path, err)
		os.Exit(1)
	}
	fd := f.Fd()
	ids, err := listCtls(fd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list: %v\n", err)
		os.Exit(1)
	}

	cmd := args[0]
	switch cmd {
	case "list":
		pat := ""
		if len(args) > 1 {
			pat = args[1]
		}
		for _, id := range ids {
			n := getName(id)
			if pat != "" && !strings.Contains(strings.ToLower(n), strings.ToLower(pat)) {
				continue
			}
			in, err := getInfo(fd, id)
			if err != nil {
				continue
			}
			fmt.Printf("%3d  %-5s n=%d  %s\n", id.Numid, typeName(in.Type), in.Count, n)
		}
	case "info":
		if len(args) < 2 {
			fmt.Println("need NAME")
			os.Exit(2)
		}
		id, err := findByName(ids, args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		in, err := getInfo(fd, id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "info: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("numid=%d iface=%d type=%s count=%d\n", id.Numid, id.Iface, typeName(in.Type), in.Count)
		switch in.Type {
		case tEnum:
			for i, s := range enumNames(fd, id) {
				fmt.Printf("  [%d] %s\n", i, s)
			}
		case tInt:
			fmt.Printf("  min=%d max=%d step=%d\n",
				binary.LittleEndian.Uint32(in.Value[0:4]),
				binary.LittleEndian.Uint32(in.Value[4:8]),
				binary.LittleEndian.Uint32(in.Value[8:12]))
		}
	case "get":
		if len(args) < 2 {
			fmt.Println("need NAME")
			os.Exit(2)
		}
		id, err := findByName(ids, args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		in, _ := getInfo(fd, id)
		v, err := readCtl(fd, id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read: %v\n", err)
			os.Exit(1)
		}
		buf := valBytes(v)
		switch in.Type {
		case tEnum:
			items := enumNames(fd, id)
			for i := uint32(0); i < in.Count; i++ {
				idx := binary.LittleEndian.Uint32(buf[i*4 : i*4+4])
				s := ""
				if int(idx) < len(items) {
					s = items[idx]
				}
				fmt.Printf("%d(%s)", idx, s)
				if i+1 < in.Count {
					fmt.Print(" ")
				}
			}
			fmt.Println()
		case tInt, tBool:
			for i := uint32(0); i < in.Count; i++ {
				fmt.Printf("%d", binary.LittleEndian.Uint32(buf[i*4:i*4+4]))
				if i+1 < in.Count {
					fmt.Print(", ")
				}
			}
			fmt.Println()
		default:
			fmt.Printf("raw=% x\n", buf[:in.Count*4])
		}
	case "set":
		if len(args) < 3 {
			fmt.Println("need NAME VALUE...")
			os.Exit(2)
		}
		id, err := findByName(ids, args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		in, err := getInfo(fd, id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "info: %v\n", err)
			os.Exit(1)
		}
		vals := args[2:]
		if len(vals) != int(in.Count) {
			fmt.Fprintf(os.Stderr, "control %q needs %d value(s), got %d\n", args[1], in.Count, len(vals))
			os.Exit(2)
		}
		var v elemValue
		v.ID = id
		buf := valBytes(&v)
		switch in.Type {
		case tEnum:
			items := enumNames(fd, id)
			for i, s := range vals {
				idx := -1
				if n, e := strconv.Atoi(s); e == nil {
					idx = n
				} else {
					for k, it := range items {
						if strings.EqualFold(it, s) {
							idx = k
							break
						}
					}
				}
				if idx < 0 || idx >= len(items) {
					fmt.Fprintf(os.Stderr, "bad enum value %q (0..%d)\n", s, len(items)-1)
					os.Exit(2)
				}
				binary.LittleEndian.PutUint32(buf[i*4:i*4+4], uint32(idx))
			}
		case tInt, tBool:
			for i, s := range vals {
				if strings.EqualFold(s, "on") {
					s = "1"
				} else if strings.EqualFold(s, "off") {
					s = "0"
				}
				n, e := strconv.Atoi(s)
				if e != nil {
					fmt.Fprintf(os.Stderr, "bad int %q\n", s)
					os.Exit(2)
				}
				binary.LittleEndian.PutUint32(buf[i*4:i*4+4], uint32(n))
			}
		default:
			fmt.Fprintf(os.Stderr, "type %s not supported\n", typeName(in.Type))
			os.Exit(2)
		}
		if err := ioctl(fd, req(0x13, elemValSize), unsafe.Pointer(&v)); err != nil {
			fmt.Fprintf(os.Stderr, "write: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("ok")
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		os.Exit(2)
	}
}
