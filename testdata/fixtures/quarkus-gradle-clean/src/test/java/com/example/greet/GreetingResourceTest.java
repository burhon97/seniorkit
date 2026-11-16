package com.example.greet;

import static io.restassured.RestAssured.given;
import static org.hamcrest.Matchers.is;

import io.quarkus.test.junit.QuarkusTest;
import org.junit.jupiter.api.Test;

@QuarkusTest
class GreetingResourceTest {
  @Test
  void greetsByName() {
    given().queryParam("name", "Ada").when().get("/greet").then().statusCode(200).body("message", is("Hello, Ada!"));
  }

  @Test
  void rejectsBlankName() {
    given().queryParam("name", "").when().get("/greet").then().statusCode(400);
  }
}
