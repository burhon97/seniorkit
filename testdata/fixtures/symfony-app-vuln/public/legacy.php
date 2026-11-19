<?php

ini_set('display_errors', '1');
extract($_GET);
include $_GET['page'] . '.php';
echo "Hello " . $_GET['name'];
header('Access-Control-Allow-Origin: *');
