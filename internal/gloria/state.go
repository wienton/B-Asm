/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package gloria

import (
	"errors"
)

type compilerState struct {
	vars                 map[string]int
	declared             map[string]bool
	mutable              map[string]bool
	varTypes             map[string]typeLayout
	pointerOrigins       map[string]string
	constants            map[string]constantValue
	pinnedVariables      map[string]int
	pinnedRegisters      []int
	sliceLengths         map[string]int
	staticStringOrder    []string
	staticStringRefs     map[string][]int
	staticStringBase     int
	staticPool           *staticStringPool
	filename             string
	functionName         string
	structs              map[string]typeLayout
	stackOffset          int
	fiberSchedulerOffset int
	fiberStackPoolOffset int
	structReturnOffset   int
	fiberEnabled         bool
	inFiberBody          bool
	fiberLocalOffset     int
	fiberLocals          map[string]int
	loopStack            []*loopControl
	pendingRelocations   *[]Relocation
	disablePeephole      bool
	disableAssertions    bool
	strict               bool
	shadowed             map[string][]localBindingSnapshot
	activeRegion         string
	regionStack          []string
	functionBodyOffset   int
}

const (
	fiberStorageOffset = 64
	fiberStorageSlots  = 8
)

type localBindingSnapshot struct {
	offset           int
	mutable          bool
	typeOf           typeLayout
	pointerOrigin    string
	hasPointerOrigin bool
	sliceLength      int
	hasSliceLength   bool
}

type constantValue struct {
	value  uint64
	typeOf typeLayout
}

func newCompilerState(structTables ...map[string]typeLayout) *compilerState {
	structs := make(map[string]typeLayout)
	if len(structTables) != 0 && structTables[0] != nil {
		structs = structTables[0]
	}
	return &compilerState{
		vars:             make(map[string]int),
		declared:         make(map[string]bool),
		mutable:          make(map[string]bool),
		varTypes:         make(map[string]typeLayout),
		pointerOrigins:   make(map[string]string),
		constants:        make(map[string]constantValue),
		pinnedVariables:  make(map[string]int),
		sliceLengths:     make(map[string]int),
		staticStringRefs: make(map[string][]int),
		structs:          structs,
		fiberLocals:      make(map[string]int),
		shadowed:         make(map[string][]localBindingSnapshot),
		stackOffset:      0,
	}
}

func (s *compilerState) declareFiberLocal(name string, valueType typeLayout) (int, error) {
	if !s.inFiberBody {
		return 0, errors.New("fiber local declared outside a fiber body")
	}
	if s.declared[name] {
		return 0, errors.New("variable '" + name + "' redeclared")
	}
	allocationSize := valueType.size
	if allocationSize < 8 {
		allocationSize = 8
	}
	allocationSize = (allocationSize + 7) / 8 * 8
	if s.fiberLocalOffset+allocationSize > fiberStorageOffset {
		return 0, errors.New("fiber locals exceed the available 64-byte frame area")
	}
	offset := s.fiberLocalOffset
	s.fiberLocalOffset += allocationSize
	s.vars[name] = offset
	s.declared[name] = true
	s.varTypes[name] = valueType
	s.fiberLocals[name] = offset
	return offset, nil
}

func (s *compilerState) allocateHiddenStackSlot() (int, error) {
	if s.stackOffset <= -128 {
		return 0, errors.New("function stack frame capacity exceeded")
	}
	s.stackOffset -= 8
	return s.stackOffset, nil
}

func (s *compilerState) getStackOffset(name string) (int, error) {
	if !s.declared[name] {
		if suggestion, found := s.suggestName(name); found {
			return 0, errors.New("variable '" + name + "' is not declared; did you mean '" + suggestion + "'?")
		}
		return 0, errors.New("variable '" + name + "' is not declared! Use 'let " + name + " = ...'")
	}
	return s.vars[name], nil
}

func (s *compilerState) requireMutable(name string) error {
	if !s.mutable[name] {
		return errors.New("cannot assign to immutable variable '" + name + "'; declare it with 'let mut'")
	}
	return nil
}

func (s *compilerState) declareAndAlloc(name string) (int, error) {
	return s.declareTypedAndAlloc(name, typeLayout{name: "u64", size: 8})
}

func (s *compilerState) declareTypedAndAlloc(name string, valueType typeLayout) (int, error) {
	if s.declared[name] {
		return 0, errors.New("variable '" + name + "' redeclared")
	}
	if _, exists := s.constants[name]; exists {
		return 0, errors.New("name '" + name + "' is already a constant")
	}
	allocationSize := valueType.size
	if allocationSize < 8 {
		allocationSize = 8
	}
	allocationSize = (allocationSize + 7) / 8 * 8
	if s.stackOffset-allocationSize < -128 {
		return 0, errors.New("function stack frame capacity exceeded")
	}
	s.stackOffset -= allocationSize
	s.vars[name] = s.stackOffset
	s.declared[name] = true
	s.varTypes[name] = valueType
	return s.stackOffset, nil
}

func (s *compilerState) declareConstant(name string, value uint64, valueType typeLayout) error {
	if s.declared[name] {
		return errors.New("name '" + name + "' is already a variable")
	}
	if _, exists := s.constants[name]; exists {
		return errors.New("constant '" + name + "' redeclared")
	}
	s.constants[name] = constantValue{value: value, typeOf: valueType}
	return nil
}

func (s *compilerState) getConstant(name string) (constantValue, bool) {
	value, exists := s.constants[name]
	return value, exists
}

func (s *compilerState) setType(name string, valueType typeLayout) {
	s.varTypes[name] = valueType
}

func (s *compilerState) undeclareLocal(name string) {
	s.removeLocal(name)
	stack := s.shadowed[name]
	if len(stack) == 0 {
		return
	}
	snapshot := stack[len(stack)-1]
	if len(stack) == 1 {
		delete(s.shadowed, name)
	} else {
		s.shadowed[name] = stack[:len(stack)-1]
	}
	s.vars[name] = snapshot.offset
	s.declared[name] = true
	s.mutable[name] = snapshot.mutable
	s.varTypes[name] = snapshot.typeOf
	if snapshot.hasPointerOrigin {
		s.pointerOrigins[name] = snapshot.pointerOrigin
	}
	if snapshot.hasSliceLength {
		s.sliceLengths[name] = snapshot.sliceLength
	}
}

func (s *compilerState) shadowLocal(name string) {
	if !s.declared[name] {
		return
	}
	snapshot := localBindingSnapshot{
		offset:  s.vars[name],
		mutable: s.mutable[name],
		typeOf:  s.varTypes[name],
	}
	snapshot.pointerOrigin, snapshot.hasPointerOrigin = s.pointerOrigins[name]
	snapshot.sliceLength, snapshot.hasSliceLength = s.sliceLengths[name]
	s.shadowed[name] = append(s.shadowed[name], snapshot)
	s.removeLocal(name)
}

func (s *compilerState) removeLocal(name string) {
	delete(s.vars, name)
	delete(s.declared, name)
	delete(s.mutable, name)
	delete(s.varTypes, name)
	delete(s.pointerOrigins, name)
	delete(s.sliceLengths, name)
	delete(s.constants, name)
}

func (s *compilerState) getType(name string) (typeLayout, error) {
	if !s.declared[name] {
		if suggestion, found := s.suggestName(name); found {
			return typeLayout{}, errors.New("variable '" + name + "' is not declared; did you mean '" + suggestion + "'?")
		}
		return typeLayout{}, errors.New("variable '" + name + "' is not declared")
	}
	return s.varTypes[name], nil
}

func (s *compilerState) suggestName(name string) (string, bool) {
	limit := 2
	if len(name) > 8 {
		limit = 3
	}
	bestDistance := limit + 1
	bestName := ""
	for candidate := range s.declared {
		distance := editDistance(name, candidate)
		if distance < bestDistance {
			bestDistance = distance
			bestName = candidate
		}
	}
	return bestName, bestName != ""
}

func editDistance(left, right string) int {
	previous := make([]int, len(right)+1)
	for index := range previous {
		previous[index] = index
	}
	for leftIndex := 1; leftIndex <= len(left); leftIndex++ {
		current := make([]int, len(right)+1)
		current[0] = leftIndex
		for rightIndex := 1; rightIndex <= len(right); rightIndex++ {
			cost := 0
			if left[leftIndex-1] != right[rightIndex-1] {
				cost = 1
			}
			current[rightIndex] = min(current[rightIndex-1]+1, previous[rightIndex]+1, previous[rightIndex-1]+cost)
		}
		previous = current
	}
	return previous[len(right)]
}
