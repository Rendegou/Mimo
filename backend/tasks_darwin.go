package backend

/*
#include <libproc.h>
#include <sys/proc_info.h>
#include <sys/proc.h>
#include <sys/resource.h>
static int mimo_io(int pid, uint64_t *out) {
 struct rusage_info_v2 info;
 if (proc_pid_rusage(pid, RUSAGE_INFO_V2, (rusage_info_t *)&info) != 0) return 0;
 out[0]=info.ri_diskio_bytesread;
 out[1]=info.ri_diskio_byteswritten;
 return 1;
}
// XNU's unique thread IDs pair with PROC_PIDTHREADID64INFO.
// Older systems may decline this flavor, leaving process data usable.
#ifndef PROC_PIDLISTTHREADIDS
#define PROC_PIDLISTTHREADIDS 28
#endif
*/
import "C"
import (
	"syscall"
	"unsafe"
)

func darwinCreation(b C.struct_proc_bsdinfo) uint64 {
	return uint64(b.pbi_start_tvsec)*1e6 + uint64(b.pbi_start_tvusec)
}

// ProcessCreation reads the same start token as the macOS sampler.
func ProcessCreation(pid uint32) (uint64, error) {
	if pid > 1<<31-1 {
		return 0, syscall.ESRCH
	}
	var b C.struct_proc_bsdinfo
	size := C.int(unsafe.Sizeof(b))
	n, err := C.proc_pidinfo(C.int(pid), C.PROC_PIDTBSDINFO, 0, unsafe.Pointer(&b), size)
	if n != size {
		if err != nil {
			return 0, err
		}
		return 0, syscall.ESRCH
	}
	if b.pbi_status == C.SZOMB {
		return 0, syscall.ESRCH
	}
	return darwinCreation(b), nil
}

func physical(string) bool { return true }
func tasks() []task {
	n := int(C.proc_listallpids(nil, 0))
	if n <= 0 {
		return nil
	}
	ids := make([]C.int, n+128)
	n = int(C.proc_listallpids(unsafe.Pointer(&ids[0]), C.int(len(ids)*4)))
	var rows []task
	var tids []uint64
	for _, pid := range ids[:min(len(ids), max(0, n))] {
		if pid <= 0 {
			continue
		}
		var p C.struct_proc_taskallinfo
		size := C.int(unsafe.Sizeof(p))
		if C.proc_pidinfo(pid, C.PROC_PIDTASKALLINFO, 0, unsafe.Pointer(&p), size) != size {
			continue
		}
		b, t := p.pbsd, p.ptinfo
		name := C.GoString(&b.pbi_name[0])
		if name == "" {
			name = C.GoString(&b.pbi_comm[0])
		}
		created := darwinCreation(b)
		proc := task{pid: uint32(pid), name: name, created: created, ticks: uint64(t.pti_total_user+t.pti_total_system) / 100, rss: uint64(t.pti_resident_size)}
		var io [2]uint64
		if C.mimo_io(pid, (*C.uint64_t)(unsafe.Pointer(&io[0]))) != 0 {
			proc.io = &io
		}
		rows = append(rows, proc)
		count := int(t.pti_threadnum) + 16
		if count < 16 || count > 1<<20 {
			continue
		}
		if cap(tids) < count {
			tids = make([]uint64, count)
		}
		nbytes := C.proc_pidinfo(pid, C.PROC_PIDLISTTHREADIDS, 0, unsafe.Pointer(&tids[0]), C.int(len(tids)*8))
		for _, tid := range tids[:max(0, int(nbytes)/8)] {
			var th C.struct_proc_threadinfo
			size = C.int(unsafe.Sizeof(th))
			if tid == 0 || C.proc_pidinfo(pid, C.PROC_PIDTHREADID64INFO, C.uint64_t(tid), unsafe.Pointer(&th), size) != size {
				continue
			}
			rows = append(rows, task{pid: proc.pid, tid: tid, created: created, name: name, ticks: uint64(th.pth_user_time+th.pth_system_time) / 100})
		}
	}
	return rows
}
