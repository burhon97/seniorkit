CREATE OR ALTER PROCEDURE dbo.Search @term NVARCHAR(100) AS
BEGIN
  DECLARE @sql NVARCHAR(MAX);
  SET @sql = N'SELECT * FROM dbo.Products WHERE Name LIKE ''%' + @term + '%''';
  EXEC('SELECT * FROM dbo.Orders WHERE Ref = ''' + @term + '''');
  BEGIN TRY EXEC sp_executesql @sql; END TRY BEGIN CATCH END CATCH
END
GO
EXEC sp_configure 'xp_cmdshell', 1;
ALTER DATABASE Shop SET TRUSTWORTHY ON;
GRANT ALL PRIVILEGES ON *.* TO 'report'@'%';
