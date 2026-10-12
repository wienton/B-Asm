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

TEXT ·copyWords(SB), NOSPLIT, $0-24
	MOVQ destination+0(FP), DI
	MOVQ source+8(FP), SI
	MOVQ count+16(FP), CX
	TESTQ CX, CX
	JE copy_done
	REP; MOVSQ
copy_done:
	RET
