/*
* Copyright (c) 2026 forgezero-cli
*
* This program is free software: you can redistribute it and/or modify
* it under the terms of the GNU General Public License as published by
* the Free Software Foundation, either version 3 of the License, or
* (at your option) any later version.
*
* This program is distributed in the hope that it will be useful,
* but WITHOUT ANY WARRANTY; without even the implied warranty of
* MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
* GNU General Public License for more details.
*
* You should have received a copy of the GNU General Public License
* along with this program. If not, see <https://www.gnu.org/licenses/>.
 */


//go:build amd64

#include "textflag.h"

TEXT ·fiberFrameSize(SB), NOSPLIT, $0-8
	MOVQ $136, AX
	MOVQ AX, ret+0(FP)
	RET

TEXT ·fiberSwitchStack(SB), NOSPLIT, $0-16
	MOVQ currentSP+0(FP), AX
	MOVQ SP, 0(AX)
	MOVQ nextSP+8(FP), SP
	RET
