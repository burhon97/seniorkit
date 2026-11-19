import 'dart:io';

import 'package:shelf/shelf.dart';
import 'package:shelf/shelf_io.dart' as io;
import 'package:shelf_router/shelf_router.dart';

void main() async {
  final router = Router()
    ..get('/files/<name>', (Request request, String name) => Response.ok(File('/srv/files/$name').readAsStringSync()))
    ..post('/export', (Request request) async {
      final dir = request.url.queryParameters['dir'];
      await Process.run('sh', ['-c', 'zip -r /tmp/out.zip $dir']);
      return Response.ok('ok', headers: {'Access-Control-Allow-Origin': '*'});
    });
  print('listening');
  await io.serve(router.call, InternetAddress.anyIPv4, 8080);
}
