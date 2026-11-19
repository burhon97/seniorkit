// ignore_for_file: avoid_print
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:sqflite/sqflite.dart';
import 'package:webview_flutter/webview_flutter.dart';

Future<void> saveSession(String token) async {
  final prefs = await SharedPreferences.getInstance();
  await prefs.setString('auth_token', token);
  print('session token: $token');
}

HttpClient insecureClient() {
  final client = HttpClient();
  client.badCertificateCallback = (cert, host, port) => true;
  return client;
}

Future<List<Map<String, Object?>>> findAccount(Database db, String name) =>
    db.rawQuery("SELECT * FROM accounts WHERE name = '$name'");

Future<http.Response> balance() => http.get(Uri.parse('http://bank.example.com/balance'));

String resetCode() {
  final resetToken = Random().nextInt(999999).toString();
  return resetToken;
}

String cacheKey(String url) => md5.convert(utf8.encode(url)).toString();

WebViewController help() => WebViewController()..addJavaScriptChannel('bank', onMessageReceived: (_) {});

class TransferButton extends StatelessWidget {
  const TransferButton({super.key});

  Future<void> _send(BuildContext context) async {
    try {
      await balance();
    } catch (e) {}
    await Future<void>.delayed(const Duration(seconds: 1));
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) => TextButton(onPressed: () => _send(context), child: const Text('Send'));
}
