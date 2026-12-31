package disk

/*
#cgo LDFLAGS: -framework CoreServices
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdint.h>
#include <stdlib.h>

extern void fseCB(uintptr_t info, size_t num, char **paths, FSEventStreamEventFlags *flags);

static void fseBridge(ConstFSEventStreamRef stream, void *info, size_t num, void *paths,
	const FSEventStreamEventFlags *flags, const FSEventStreamEventId *ids) {
	fseCB((uintptr_t)info, num, (char **)paths, (FSEventStreamEventFlags *)flags);
}

typedef struct {
	FSEventStreamRef stream;
	dispatch_queue_t queue;
} fse;

static void fseNop(void *ctx) {}

// fseStart replays the history of root since an event id, delivering it to
// fseCB on a private queue. The Go handle travels as the callback's info.
static fse *fseStart(const char *root, FSEventStreamEventId since, uintptr_t handle) {
	CFStringRef path = CFStringCreateWithCString(NULL, root, kCFStringEncodingUTF8);
	CFArrayRef paths = CFArrayCreate(NULL, (const void **)&path, 1, &kCFTypeArrayCallBacks);
	FSEventStreamContext ctx = {0, (void *)handle, NULL, NULL, NULL};
	FSEventStreamRef s = FSEventStreamCreate(NULL, fseBridge, &ctx, paths, since, 0, kFSEventStreamCreateFlagNone);
	CFRelease(paths);
	CFRelease(path);
	if (!s) return NULL;
	fse *f = malloc(sizeof *f);
	f->stream = s;
	f->queue = dispatch_queue_create("overload.fsevents", NULL);
	FSEventStreamSetDispatchQueue(s, f->queue);
	if (!FSEventStreamStart(s)) {
		FSEventStreamInvalidate(s);
		FSEventStreamRelease(s);
		dispatch_release(f->queue);
		free(f);
		return NULL;
	}
	return f;
}

// fseStop tears the stream down, waiting for in-flight callbacks to finish.
static void fseStop(fse *f) {
	FSEventStreamStop(f->stream);
	FSEventStreamInvalidate(f->stream);
	dispatch_sync_f(f->queue, NULL, fseNop);
	FSEventStreamRelease(f->stream);
	dispatch_release(f->queue);
	free(f);
}
*/
import "C"

import (
	"path/filepath"
	"runtime/cgo"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// historyTimeout bounds the wait for the kernel to replay past events.
const historyTimeout = 5 * time.Second

// events collects what FSEvents reports while replaying history.
type events struct {
	mu    sync.Mutex
	paths []string
	flags []C.FSEventStreamEventFlags
	done  chan struct{} // closed once the replay is complete
	once  sync.Once
}

//export fseCB
func fseCB(info C.uintptr_t, num C.size_t, paths **C.char, flags *C.FSEventStreamEventFlags) {
	ev := cgo.Handle(info).Value().(*events)
	pp := unsafe.Slice(paths, num)
	ff := unsafe.Slice(flags, num)
	ev.mu.Lock()
	defer ev.mu.Unlock()
	for i := range pp {
		ev.paths = append(ev.paths, C.GoString(pp[i]))
		ev.flags = append(ev.flags, ff[i])
		if ff[i]&C.kFSEventStreamEventFlagHistoryDone != 0 {
			ev.once.Do(func() { close(ev.done) })
		}
	}
}

// currentEventID is the id of the most recent filesystem event.
func currentEventID() uint64 { return uint64(C.FSEventsGetCurrentEventId()) }

// changedSince lists the directories under root that changed since event id
// since. deep holds directories whose events were coalesced, so their whole
// subtree must be re-read. full reports that the history can't be trusted and
// everything must be rescanned.
func changedSince(root string, since uint64) (dirs, deep []string, full bool) {
	root = strings.TrimRight(filepath.Clean(root), "/")
	ev := &events{done: make(chan struct{})}
	h := cgo.NewHandle(ev)
	defer h.Delete()

	croot := C.CString(root)
	defer C.free(unsafe.Pointer(croot))
	stream := C.fseStart(croot, C.FSEventStreamEventId(since), C.uintptr_t(h))
	if stream == nil {
		return nil, nil, true
	}
	replayed := false
	select {
	case <-ev.done:
		replayed = true
	case <-time.After(historyTimeout):
	}
	C.fseStop(stream)
	if !replayed {
		return nil, nil, true
	}

	const untrusted = C.kFSEventStreamEventFlagRootChanged | C.kFSEventStreamEventFlagEventIdsWrapped |
		C.kFSEventStreamEventFlagUserDropped | C.kFSEventStreamEventFlagKernelDropped
	seen := map[string]bool{}
	ev.mu.Lock()
	defer ev.mu.Unlock()
	for i, raw := range ev.paths {
		fl := ev.flags[i]
		if fl&C.kFSEventStreamEventFlagHistoryDone != 0 {
			continue
		}
		if fl&untrusted != 0 {
			full = true
		}
		p := strings.TrimRight(filepath.Clean(raw), "/")
		if p == "" || !within(p, root) {
			continue
		}
		switch {
		case fl&C.kFSEventStreamEventFlagMustScanSubDirs == 0:
			if !seen[p] {
				seen[p] = true
				dirs = append(dirs, p)
			}
		case p == root || strings.HasPrefix(root, p+"/"):
			full = true
		case !seen[p]:
			seen[p] = true
			deep = append(deep, p)
		}
	}
	return dirs, deep, full
}
