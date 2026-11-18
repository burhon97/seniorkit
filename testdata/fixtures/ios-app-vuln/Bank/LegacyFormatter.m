#import <Foundation/Foundation.h>
#import <UIKit/UIKit.h>

void LogMessage(NSString *message) {
    NSLog(message);
    char buffer[16];
    strcpy(buffer, [message UTF8String]);
}
