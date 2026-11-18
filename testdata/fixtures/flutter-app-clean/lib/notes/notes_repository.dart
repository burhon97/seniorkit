import 'package:dio/dio.dart';

class Note {
  const Note({required this.id, required this.title});

  factory Note.fromJson(Map<String, dynamic> json) =>
      Note(id: json['id'] as int, title: json['title'] as String);

  final int id;
  final String title;
}

class NotesRepository {
  NotesRepository(this._dio);

  final Dio _dio;

  Future<List<Note>> fetchNotes() async {
    final response = await _dio.get<List<dynamic>>('/notes');
    return (response.data ?? [])
        .map((e) => Note.fromJson(e as Map<String, dynamic>))
        .toList();
  }
}

Dio createDio() => Dio(
      BaseOptions(
        baseUrl: 'https://api.example.com',
        connectTimeout: const Duration(seconds: 5),
        receiveTimeout: const Duration(seconds: 10),
      ),
    );
