import { Body, Controller, Post } from '@nestjs/common'

@Controller('users')
export class UsersController {
  @Post()
  create(@Body() body: any) {
    return { name: body.name, role: body.role }
  }
}
