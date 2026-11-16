package com.example.greet;

import jakarta.enterprise.context.ApplicationScoped;

@ApplicationScoped
public class GreetingService {
  private final GreetingConfig config;

  public GreetingService(GreetingConfig config) {
    this.config = config;
  }

  public String greet(String name) {
    return config.prefix() + ", " + name + "!";
  }
}
