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

package gloria

import "encoding/binary"

type staticStringPool struct {
	order []string
	refs  map[string][]int
}

func newStaticStringPool() *staticStringPool {
	return &staticStringPool{refs: make(map[string][]int)}
}

func emitStaticStringAddress(out []byte, state *compilerState, value string) []byte {
	position := len(out)
	out = append(out, 0x48, 0x8D, 0x05, 0, 0, 0, 0)
	if _, exists := state.staticStringRefs[value]; !exists {
		state.staticStringOrder = append(state.staticStringOrder, value)
	}
	state.staticStringRefs[value] = append(state.staticStringRefs[value], position+3)
	return out
}

func finalizeFunction(out []byte, state *compilerState) []byte {
	if !state.disablePeephole {
		var offsets []int
		out, offsets = peepholeWithOffsets(out)
		for value, references := range state.staticStringRefs {
			for index, reference := range references {
				references[index] = offsets[reference]
			}
			state.staticStringRefs[value] = references
		}
		if state.pendingRelocations != nil {
			for index := range *state.pendingRelocations {
				relocation := &(*state.pendingRelocations)[index]
				relocation.CallInstructionOffset = offsets[relocation.CallInstructionOffset]
			}
		}
	}
	if len(state.staticStringOrder) == 0 {
		return out
	}
	for _, value := range state.staticStringOrder {
		if _, exists := state.staticPool.refs[value]; !exists {
			state.staticPool.order = append(state.staticPool.order, value)
		}
		for _, reference := range state.staticStringRefs[value] {
			state.staticPool.refs[value] = append(state.staticPool.refs[value], state.staticStringBase+reference)
		}
	}
	return out
}

func (pool *staticStringPool) appendData(out []byte) []byte {
	for _, value := range pool.order {
		dataPosition := len(out)
		if len(value) != 0 && value[0] == 0 {
			out = append(out, value[1:]...)
		} else {
			out = append(out, parseStringLiteral(value)...)
		}
		out = append(out, 0)
		for _, reference := range pool.refs[value] {
			displacement := int32(dataPosition - (reference + 4))
			binary.LittleEndian.PutUint32(out[reference:reference+4], uint32(displacement))
		}
	}
	return out
}
