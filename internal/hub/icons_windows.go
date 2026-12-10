package hub

import (
	"bytes"
	"image"
	"image/png"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iconShell32 = windows.NewLazySystemDLL("shell32.dll")
	iconUser32  = windows.NewLazySystemDLL("user32.dll")
	iconGDI32   = windows.NewLazySystemDLL("gdi32.dll")

	shGetFileInfo      = iconShell32.NewProc("SHGetFileInfoW")
	shParseDisplayName = iconShell32.NewProc("SHParseDisplayName")
	shGetImageList     = iconShell32.NewProc("SHGetImageList")
	destroyIcon        = iconUser32.NewProc("DestroyIcon")
	drawIconEx         = iconUser32.NewProc("DrawIconEx")
	createCompatibleDC = iconGDI32.NewProc("CreateCompatibleDC")
	createDIBSection   = iconGDI32.NewProc("CreateDIBSection")
	deleteDC           = iconGDI32.NewProc("DeleteDC")
	deleteObject       = iconGDI32.NewProc("DeleteObject")
	selectObject       = iconGDI32.NewProc("SelectObject")
	gdiFlush           = iconGDI32.NewProc("GdiFlush")
)

type shellFileInfo struct {
	icon        uintptr
	index       int32
	attributes  uint32
	displayName [260]uint16
	typeName    [80]uint16
}

func localIcon(item Item) []byte {
	done, err := initShell()
	if err != nil {
		return nil
	}
	defer done()
	for _, path := range []string{item.Link, item.Exe} {
		if data := shellIcon(path, false); len(data) > 0 {
			return data
		}
	}
	if item.Kind == KindStore {
		return shellIcon(item.Target, true)
	}
	return nil
}

func shellIcon(path string, namespace bool) []byte {
	if path == "" {
		return nil
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	const shgfiIcon = 0x100
	const shgfiPIDL = 0x008
	const shgfiSysIconIndex = 0x4000
	var info shellFileInfo
	var result uintptr
	if namespace {
		var pidl unsafe.Pointer
		hr, _, _ := shParseDisplayName.Call(uintptr(unsafe.Pointer(file)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0)
		if int32(hr) < 0 || pidl == nil {
			return nil
		}
		defer windows.CoTaskMemFree(pidl)
		result, _, _ = shGetFileInfo.Call(uintptr(pidl), 0, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), shgfiIcon|shgfiSysIconIndex|shgfiPIDL)
	} else {
		result, _, _ = shGetFileInfo.Call(uintptr(unsafe.Pointer(file)), 0, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), shgfiIcon|shgfiSysIconIndex)
	}
	if result == 0 || info.icon == 0 {
		return nil
	}
	defer destroyIcon.Call(info.icon)
	// The shell's large icon is 32 px; its extra-large list has the sharp 48 px one.
	if large := extraLargeIcon(info.index); large != 0 {
		defer destroyIcon.Call(large)
		return encodeIcon(large)
	}
	return encodeIcon(info.icon)
}

// extraLargeIcon takes an icon from the system image list of 48 px icons.
func extraLargeIcon(index int32) uintptr {
	const shilExtraLarge, ildTransparent, getIconSlot = 2, 1, 10
	iidImageList := windows.GUID{Data1: 0x46EB5926, Data2: 0x582E, Data3: 0x4017, Data4: [8]byte{0x9F, 0xDF, 0xE8, 0x99, 0x8D, 0xAA, 0x09, 0x50}}
	var list *struct{ vtable *[getIconSlot + 1]uintptr }
	if hr, _, _ := shGetImageList.Call(shilExtraLarge, uintptr(unsafe.Pointer(&iidImageList)), uintptr(unsafe.Pointer(&list))); hr != 0 || list == nil {
		return 0
	}
	defer syscall.SyscallN(list.vtable[2], uintptr(unsafe.Pointer(list))) // Release
	var icon uintptr
	syscall.SyscallN(list.vtable[getIconSlot], uintptr(unsafe.Pointer(list)), uintptr(index), ildTransparent, uintptr(unsafe.Pointer(&icon)))
	return icon
}

type bitmapInfoHeader struct {
	size                        uint32
	width, height               int32
	planes, bitsPerPixel        uint16
	compression, sizeImage      uint32
	xResolution, yResolution    int32
	colorsUsed, colorsImportant uint32
}

func encodeIcon(icon uintptr) []byte {
	const size = 48
	const drawNormal = 3
	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer deleteDC.Call(dc)
	header := bitmapInfoHeader{width: size, height: -size, planes: 1, bitsPerPixel: 32}
	header.size = uint32(unsafe.Sizeof(header))
	var bits unsafe.Pointer
	bitmap, _, _ := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return nil
	}
	defer deleteObject.Call(bitmap)
	if bits == nil {
		return nil
	}
	previous, _, _ := selectObject.Call(dc, bitmap)
	if previous == 0 {
		return nil
	}
	defer selectObject.Call(dc, previous)

	// Draw on black and white to recover transparency for alpha and mask icons.
	pixels := unsafe.Slice((*byte)(bits), size*size*4)
	clear(pixels)
	if ok, _, _ := drawIconEx.Call(dc, 0, 0, icon, size, size, 0, 0, drawNormal); ok == 0 {
		return nil
	}
	gdiFlush.Call()
	black := slices.Clone(pixels)
	for i := range pixels {
		pixels[i] = 255
	}
	if ok, _, _ := drawIconEx.Call(dc, 0, 0, icon, size, size, 0, 0, drawNormal); ok == 0 {
		return nil
	}
	gdiFlush.Call()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(black); i += 4 {
		alpha := 255 - max(0, int(pixels[i])-int(black[i]))
		if alpha == 0 {
			continue
		}
		img.Pix[i+0] = byte(min(255, int(black[i+2])*255/alpha))
		img.Pix[i+1] = byte(min(255, int(black[i+1])*255/alpha))
		img.Pix[i+2] = byte(min(255, int(black[i+0])*255/alpha))
		img.Pix[i+3] = byte(alpha)
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return nil
	}
	return out.Bytes()
}
