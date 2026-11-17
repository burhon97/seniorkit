import { Body, Controller, Get, Post } from '@nestjs/common'
import { CreateNoteDto } from './create-note.dto.js'
import { NotesService, type Note } from './notes.service.js'

@Controller('notes')
export class NotesController {
  constructor(private readonly notes: NotesService) {}

  @Get()
  list(): Note[] {
    return this.notes.list()
  }

  @Post()
  create(@Body() dto: CreateNoteDto): Note {
    return this.notes.create(dto.title)
  }
}
