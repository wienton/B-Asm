//go:build arm64
// +build arm64

#include "textflag.h"

TEXT ·callRaw0(SB), NOSPLIT, $0-8
    MOVD code+0(FP), R0
    BL R0
    RET

TEXT ·callRawRet(SB), NOSPLIT, $0-8
    MOVD code+0(FP), R0
    BL R0
    RET
