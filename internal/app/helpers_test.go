package app

import "github.com/arif-rachim/ged/internal/buffer"

func posOf(l, c int) buffer.Pos { return buffer.Pos{Line: l, Col: c} }
